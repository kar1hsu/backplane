.PHONY: dev dev-down

dev:
	@bash scripts/dev $(DEV_ARGS)

dev-down:
	@bash scripts/dev --down
