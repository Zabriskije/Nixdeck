# The package from a binary built elsewhere: nothing is compiled, so no Go nor Node is fetched.
{ runCommand, binary }:

runCommand "nixdeck" { meta.mainProgram = "nixdeck"; } ''
  install -Dm755 ${binary} $out/bin/nixdeck
''
