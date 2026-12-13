# The password the VM tests sign in with, its hash, and the Python that signs curl in: it keeps the
# cookie in /tmp/jar and reads it from there on every call.
{
  hash = "$argon2id$v=19$m=19456,t=2,p=1$1wkvsbv8Ke0MF2MOpv2X8A$kI4ZyIw8EOMyTbWOs2ac7xSSDWB7CGBpzqFFwTJiP2w";

  signIn = ''
    def sign_in(machine):
        machine.succeed(
            "curl -sf -c /tmp/jar -H 'Content-Type: application/json' "
            + "-d '{\"password\":\"test\"}' http://127.0.0.1:9898/api/login"
        )
        machine.succeed("echo 'cookie = \"/tmp/jar\"' > /root/.curlrc")
  '';
}
