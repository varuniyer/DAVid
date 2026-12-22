# Running

`david hash` prompts on standard error, turns the terminal's echo off, reads a password from standard input up to the end of the first line, and gives the terminal its settings back, also when a signal ends it. At Ctrl-Z it gives the settings back before it stops, and when the shell continues it, it turns the echo off and prompts again. It prints the password's PBKDF2-HMAC-SHA-256 hash with a new salt and 600,000 iterations. It stops with an error when standard input is another type of file than a terminal, so the password stays out of every command line, file, and pipe.

```
david hash > password-hash
david -data-directory /var/lib/david -user me -password-hash password-hash
```

david serves plain HTTP on `127.0.0.1:5232`, which `-listen` changes, and checks HTTP basic authentication on every request. Put a TLS server or a tunnel in front of it.
