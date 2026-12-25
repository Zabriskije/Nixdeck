# The package from a binary built elsewhere: nothing is compiled, so no Go nor Node is fetched.
{ runCommand, binary }:

runCommand "sysdeck" { meta.mainProgram = "sysdeck"; } ''
  install -Dm755 ${binary} $out/bin/sysdeck
''
