.PHONY: env web fe server build_server down down_web clean python help

# Script paths
SCRIPTS_DIR := ./scripts
BUILD_FE_SCRIPT := $(SCRIPTS_DIR)/build_fe.sh
BUILD_SERVER_SCRIPT := $(SCRIPTS_DIR)/setup/server.sh
SETUP_PYTHON_SCRIPT := $(SCRIPTS_DIR)/setup/python.sh
COMPOSE_FILE := docker/docker-compose-postgres.yml
ENV_FILE := ./docker/.env
ENV_EXAMPLE := ./docker/.env.postgres.example
STATIC_DIR := ./bin/resources/static

env:
	@if [ ! -f "$(ENV_FILE)" ]; then \
		echo "Env file '$(ENV_FILE)' not found, using postgres example env..."; \
		cp $(ENV_EXAMPLE) $(ENV_FILE); \
	fi

# Build the backend and frontend images locally from source and start the
# single-instance quick-start stack (PostgreSQL + Redis + Gotenberg + server + web).
web: env
	@echo "Building local images and starting Coze Studio..."
	@docker compose -f $(COMPOSE_FILE) --env-file $(ENV_FILE) up -d --build

down_web:
	@echo "Stop web server in docker"
	@if [ -f "$(ENV_FILE)" ]; then \
		docker compose -f $(COMPOSE_FILE) --env-file $(ENV_FILE) down; \
	else \
		docker compose -f $(COMPOSE_FILE) down; \
	fi

down: down_web

clean: down
	@echo "Remove docker containers and local data"
	@rm -rf ./docker/data

fe:
	@bash $(BUILD_FE_SCRIPT)

server: env
	@if [ ! -d "$(STATIC_DIR)" ]; then \
		echo "Static directory '$(STATIC_DIR)' not found, building frontend..."; \
		$(MAKE) fe; \
	fi
	@bash $(BUILD_SERVER_SCRIPT) -start

build_server: env
	@bash $(BUILD_SERVER_SCRIPT)

python:
	@bash $(SETUP_PYTHON_SCRIPT)

help:
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@echo "  env          - Create docker/.env from docker/.env.postgres.example."
	@echo "  web          - Build local images and start the single-instance quick-start stack."
	@echo "  down         - Stop the quick-start stack."
	@echo "  down_web     - Alias of down."
	@echo "  clean        - Stop the stack and remove docker/data."
	@echo "  fe           - Build the frontend bundle locally."
	@echo "  server       - Build and run the Go server binary locally."
	@echo "  build_server - Build the Go server binary locally."
	@echo "  python       - Setup python environment."
	@echo "  help         - Show this help message."
