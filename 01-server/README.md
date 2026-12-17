# 01-server

## Comandos

```sh
go run .
```

## Tests

```sh
hurl --test test.hurl
```

```sh
xh GET http://localhost:8080/
xh GET http://localhost:8080/health
```

## APIs Endpoints

- `GET /` - Returns a welcome message.
- `GET /health` - Returns the health status of the server.
