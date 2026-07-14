.PHONY: build setup run clean

build:
	go build -o ds-runner .

setup:
	@bash setup.sh

run: build
	./ds-runner

clean:
	rm -rf venv ds-runner runner_audit.log
