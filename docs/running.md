# Running

`david hash` reads a password from standard input and prints its PBKDF2-HMAC-SHA-256 hash with a new salt and 600,000 iterations, so the password stays out of every command line.

```
david hash > password-hash
david -data /var/lib/david -user me -password-hash password-hash
```

david serves plain HTTP on `127.0.0.1:5232`, which `-listen` changes, and checks HTTP basic authentication on every request. Put a TLS server or a tunnel in front of it.
