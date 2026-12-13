# The password the VM tests sign in with, its hash, and the Python that signs curl in: it keeps the
# cookie in /tmp/jar and reads it from there on every call.
{
  hash = "$argon2id$v=19$m=65536,t=3,p=4$YNmKUKe7vYSBYRr17olFHQ$6IOVhAkJ+PaUQmtj+3qRaCztWeLjlH1AA0Cz3C59uBk";

  signIn = ''
    def sign_in(machine):
        machine.succeed(
            "curl -sf -c /tmp/jar -H 'Content-Type: application/json' "
            + "-d '{\"password\":\"test\"}' http://127.0.0.1:9898/api/login"
        )
        machine.succeed("echo 'cookie = \"/tmp/jar\"' > /root/.curlrc")
  '';
}
