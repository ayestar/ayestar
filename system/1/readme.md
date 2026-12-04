## system1

fast memory storage and recall

docker:
```sh
docker compose up postgres -d
cd system/1/mcp
DATABASE_URL=postgres://mem:mem@localhost:5432/mem?sslmode=disable go run .
```


old fashioned:
```sh
cd system/1/mcp
go run .
```
