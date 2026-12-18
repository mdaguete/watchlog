CGO_ENABLED=0
export CGO_ENABLED

.PHONY: all server watchdog clean run release snapshot test coverage

all: server watchdog

server:
	go build -o bin/server ./cmd/server/

watchdog:
	go build -o bin/watchdog ./cmd/watchdog/

run: server
	./bin/server

release:
	goreleaser release --clean

snapshot:
	goreleaser release --snapshot --clean

test:
	go test ./internal/... ./cmd/...

coverage:
	go test -coverprofile=coverage.out ./internal/...
	go tool cover -func=coverage.out | tail -1

clean:
	rm -rf bin/ dist/ coverage.out watchlog.db watchlog.db-wal watchlog.db-shm data.db data.db-wal data.db-shm auxiliary.db auxiliary.db-wal auxiliary.db-shm
