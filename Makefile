.PHONY: generate dev build test docker-build deploy

generate:
	npm run build
	templ generate

dev: generate
	go run ./cmd/server

build: generate
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/server ./cmd/server

test: generate
	go test -v ./...

docker-build:
	docker build -t datealex .

deploy:
	gcloud builds submit --region=us-west1 --config=cloudbuild.yaml .
