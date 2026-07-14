#!/usr/bin/env python3
"""Simulate a data cleanup pipeline."""
import time
import random

def main():
    print("Running data cleanup pipeline...")
    print()

    steps = [
        ("Loading raw data", 0.3),
        ("Removing duplicates", 0.5),
        ("Handling missing values", 0.4),
        ("Normalizing columns", 0.3),
        ("Validating schema", 0.2),
        ("Writing clean output", 0.3),
    ]

    rows_processed = 0
    for step_name, delay in steps:
        print(f"  [{step_name}]...", end=" ", flush=True)
        time.sleep(delay)
        batch = random.randint(500, 5000)
        rows_processed += batch
        print(f"done ({batch} rows)")

    print()
    print(f"Pipeline complete. Total rows processed: {rows_processed}")
    print("Output written to: ./output/clean_data.csv")

if __name__ == "__main__":
    main()
