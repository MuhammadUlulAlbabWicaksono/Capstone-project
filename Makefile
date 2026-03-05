.PHONY: up down rebuild logs test fmt baseline optimized overload compare capacity

up:
	docker compose up -d

down:
	docker compose down

rebuild:
	docker compose down
	docker compose up -d --build

logs:
	docker compose logs -f --tail=200

test:
	go test ./...

fmt:
	gofmt -w ./cmd ./internal

baseline:
	./scripts/run_baseline.sh

optimized:
	./scripts/run_optimized.sh

overload:
	./scripts/run_overload.sh

compare:
	./scripts/compare_results.py --baseline reports/baseline-summary.json --optimized reports/optimized-summary.json

capacity:
	./scripts/capacity_plan.py --summary reports/optimized-summary.json --target-rps 500 --current-instances 1 --instance-hourly-cost 0.12 --slo-p95-ms 1000 --slo-error-rate 0.01
