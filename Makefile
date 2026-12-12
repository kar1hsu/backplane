.PHONY: dev dev-down doctor migrate-status check logs backup

dev:
	@bash scripts/dev $(DEV_ARGS)

dev-down:
	@bash scripts/dev --down

doctor migrate-status check logs backup:
	@bash scripts/ops $@
