package systemd

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/godbus/dbus/v5"
)

const (
	busName      = "org.freedesktop.systemd1"
	managerPath  = dbus.ObjectPath("/org/freedesktop/systemd1")
	managerIface = "org.freedesktop.systemd1.Manager"
	unitIface    = "org.freedesktop.systemd1.Unit"
	serviceIface = "org.freedesktop.systemd1.Service"
	unitPaths    = dbus.ObjectPath("/org/freedesktop/systemd1/unit")
)

// Bus is the system's systemd, reached over the D-Bus system bus, for the given services only.
// Reading needs no privilege.
type Bus struct {
	conn  *dbus.Conn
	names []string
	known map[string]bool
	// actable is known with the groups' targets.
	actable map[string]bool
	needs   map[string][]string
}

// Connect opens a connection to the system bus, for the services named (the containers' ones)
// and the groups' targets, which are acted on but not listed, with what each service needs.
func Connect(ctx context.Context, names, groups []string, needs map[string][]string) (*Bus, error) {
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("connect to the D-Bus system bus: %w", err)
	}
	known := make(map[string]bool, len(names))
	for _, n := range names {
		known[n] = true
	}
	actable := maps.Clone(known)
	for _, g := range groups {
		actable[g] = true
	}
	return &Bus{conn: conn, names: names, known: known, actable: actable, needs: needs}, nil
}

// Close closes the connection.
func (b *Bus) Close() error {
	return b.conn.Close()
}

// unitRow is one row of ListUnitsByNames' answer, in the order of its a(ssssssouso).
type unitRow struct {
	Name, Description, LoadState, ActiveState, SubState, Following string
	Path                                                           dbus.ObjectPath
	JobID                                                          uint32
	JobType                                                        string
	JobPath                                                        dbus.ObjectPath
}

// Units asks by name, which also loads a stopped service systemd had let go of: a container
// that does not start with the machine is still listed.
func (b *Bus) Units(ctx context.Context) ([]Unit, error) {
	rows, err := b.rows(ctx)
	if err != nil {
		return nil, err
	}
	units := make([]Unit, 0, len(rows))
	for _, r := range rows {
		units = append(units, Unit{r.Name, r.Description, r.LoadState, r.ActiveState, r.SubState, b.needs[r.Name]})
	}
	sortUnits(units)
	return units, nil
}

// Restarts is how many times systemd restarted each service by itself since it was last started
// otherwise, which starts the count over.
func (b *Bus) Restarts(ctx context.Context) (map[string]int, error) {
	rows, err := b.rows(ctx)
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int, len(rows))
	for _, r := range rows {
		var n uint32
		err := b.conn.Object(busName, r.Path).
			CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, serviceIface, "NRestarts").
			Store(&n)
		if err != nil {
			return nil, fmt.Errorf("read the restarts of %s: %w", r.Name, err)
		}
		counts[r.Name] = int(n)
	}
	return counts, nil
}

// rows is what systemd says of the services it knows.
func (b *Bus) rows(ctx context.Context) ([]unitRow, error) {
	if len(b.names) == 0 {
		return nil, nil
	}
	var rows []unitRow
	err := b.conn.Object(busName, managerPath).
		CallWithContext(ctx, managerIface+".ListUnitsByNames", 0, b.names).
		Store(&rows)
	if err != nil {
		return nil, fmt.Errorf("list the services: %w", err)
	}
	return slices.DeleteFunc(rows, func(r unitRow) bool { return r.LoadState == "not-found" }), nil
}

// unit reads one unit's state from its object.
func unit(ctx context.Context, conn *dbus.Conn, path dbus.ObjectPath) (Unit, error) {
	var props map[string]dbus.Variant
	err := conn.Object(busName, path).
		CallWithContext(ctx, "org.freedesktop.DBus.Properties.GetAll", 0, unitIface).
		Store(&props)
	if err != nil {
		return Unit{}, err
	}
	str := func(key string) string {
		s, _ := props[key].Value().(string)
		return s
	}
	return Unit{Name: str("Id"), Description: str("Description"), LoadState: str("LoadState"), ActiveState: str("ActiveState"), SubState: str("SubState")}, nil
}

// Watch opens a connection of its own, so its signals reach only this watcher.
func (b *Bus) Watch(ctx context.Context) (<-chan Change, error) {
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("connect to the D-Bus system bus: %w", err)
	}
	matches := [][]dbus.MatchOption{
		{
			dbus.WithMatchInterface("org.freedesktop.DBus.Properties"),
			dbus.WithMatchMember("PropertiesChanged"),
			dbus.WithMatchPathNamespace(unitPaths),
			dbus.WithMatchArg(0, unitIface),
		},
		{dbus.WithMatchObjectPath(managerPath), dbus.WithMatchInterface(managerIface)},
	}
	for _, m := range matches {
		if err := conn.AddMatchSignalContext(ctx, m...); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("listen to systemd: %w", err)
		}
	}
	// Subscribe turns on the signals systemd sends only to clients that ask for them.
	if err := conn.Object(busName, managerPath).CallWithContext(ctx, managerIface+".Subscribe", 0).Err; err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("subscribe to systemd: %w", err)
	}

	signals := make(chan *dbus.Signal, 64)
	conn.Signal(signals)
	changes := make(chan Change, 64)
	go func() {
		defer close(changes)
		defer func() { _ = conn.Close() }()
		for {
			select {
			case <-ctx.Done():
				return
			case s, ok := <-signals:
				if !ok {
					return
				}
				c, ok := toChange(ctx, conn, s, b.known)
				c.Unit.Needs = b.needs[c.Unit.Name]
				if !ok {
					continue
				}
				select {
				case changes <- c:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return changes, nil
}

// toChange turns a signal into the change it means, if it means one for a known service.
// UnitRemoved means none: a stopped service systemd lets go of was already reported stopped, and
// stays in the list.
func toChange(ctx context.Context, conn *dbus.Conn, s *dbus.Signal, known map[string]bool) (Change, bool) {
	switch s.Name {
	case "org.freedesktop.DBus.Properties.PropertiesChanged":
		name, ok := unitName(s.Path)
		if !ok || !known[name] {
			return Change{}, false
		}
		u, err := unit(ctx, conn, s.Path)
		if err != nil {
			return Change{}, false // let go of between the signal and the read
		}
		return Change{Unit: u}, true
	case managerIface + ".UnitNew":
		name, path, ok := idAndPath(s.Body)
		if !ok || !known[name] {
			return Change{}, false
		}
		u, err := unit(ctx, conn, path)
		if err != nil {
			return Change{}, false
		}
		return Change{Unit: u}, true
	case managerIface + ".Reloading":
		// Sent with true as the reload starts and false once it is done.
		if len(s.Body) == 1 && s.Body[0] == false {
			return Change{Reset: true}, true
		}
	}
	return Change{}, false
}

// idAndPath reads the (s id, o path) body of UnitNew.
func idAndPath(body []any) (string, dbus.ObjectPath, bool) {
	if len(body) != 2 {
		return "", "", false
	}
	id, ok1 := body[0].(string)
	path, ok2 := body[1].(dbus.ObjectPath)
	return id, path, ok1 && ok2
}

// methods are the Manager's calls for each action.
var methods = map[Action]string{Start: "StartUnit", Stop: "StopUnit", Restart: "RestartUnit"}

// Act goes through polkit: systemd asks it whether this process's user may act on the unit.
func (b *Bus) Act(ctx context.Context, name string, a Action) error {
	if !a.Valid() || !b.actable[name] {
		return ErrNoUnit
	}
	err := b.conn.Object(busName, managerPath).
		CallWithContext(ctx, managerIface+"."+methods[a], 0, name, "replace").
		Err
	return actError(err, name, a)
}

// actError names the failures the caller tells apart.
func actError(err error, name string, a Action) error {
	if err == nil {
		return nil
	}
	var e dbus.Error
	if errors.As(err, &e) {
		switch e.Name {
		case "org.freedesktop.DBus.Error.AccessDenied",
			"org.freedesktop.DBus.Error.InteractiveAuthorizationRequired":
			err = ErrDenied
		case "org.freedesktop.systemd1.NoSuchUnit", "org.freedesktop.systemd1.LoadFailed":
			err = ErrNoUnit
		}
	}
	return fmt.Errorf("%s %s: %w", a, name, err)
}
