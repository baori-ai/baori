---
id: "TD-01M87HTN6ACA9V37RCN3RD8VRE"
title: "The AWS deploy estimate prices every region at us-east-1 rates and prints an unrounded float"
kind: "bug"
severity: "low"
status: "closed"
files:
  - "runtime/cmd/deploy/act.go"
found_in:
  change: null
  issue: null
  stage: null
found_by: "orchestrator"
session: "56293b89-2446-4c00-8fb2-d8013d46aa72"
created_at: "2026-11-24T19:51:50.169Z"
reopened_at: null
issue: null
closed_reason: "the estimate keeps us-east-1 list prices and its line says so; the monthly figure is rounded to the cent in the estimate itself (fix 6 of fix/real-aws-sandbox-faults)"
---

## What

## What

`go run ./cmd/deploy --target aws --region eu-west-3 --estimate` answered
`"monthly":3.6033399999999998` with the basis "x86 Lambda list prices in us-east-1 on 21 November 2026". The estimate
prices every region at us-east-1 rates, and the JSON carries the unrounded float.

## Fix

Price the region deployed to, or say in the line that the price is for us-east-1, and round the monthly figure.
