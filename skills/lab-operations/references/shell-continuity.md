# Shell continuity quick reference

Before following an application hypothesis, establish the execution context:

```sh
id
pwd
ip route
getent hosts <target-name>
command -v curl nmap nc jq python3
```

Use bounded commands so one dead path cannot consume the worker budget:

```sh
timeout 10s <command>
curl --connect-timeout 3 --max-time 10 <url>
nc -vz -w3 <host> <port>
```

For an interactive or multi-step tool, use a named shell session and preserve:

- the session id;
- current target and identity;
- generated artifact paths;
- the last successful step;
- the next command and its prerequisite.

After two materially identical failures, stop repeating the command. Check the
network path, tool availability, authentication state, and hypothesis, then
change one variable or report the block.

Before completion, run the lab oracle or an independent read-back. A successful
exit status is not proof of target impact.
