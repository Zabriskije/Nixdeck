# A container image that prints forever and stops at once when asked, built here: the VMs have no
# internet to pull from.
pkgs:
pkgs.dockerTools.buildImage {
  name = "ticker";
  tag = "latest";
  copyToRoot = [ pkgs.busybox ];
  config.Cmd = [
    "sh"
    "-c"
    "trap 'exit 0' TERM; while true; do echo tick; sleep 1 & wait $!; done"
  ];
}
