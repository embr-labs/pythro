#!/usr/bin/env python3
"""Simulate a data cleanup pipeline and write cleaned CSV."""
import time
import random
import os
import csv

def main():
    output_dir = os.path.join(os.path.dirname(__file__), "..", "output")
    os.makedirs(output_dir, exist_ok=True)
    output_file = os.path.join(output_dir, "clean_data.csv")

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

    # Write sample CSV
    with open(output_file, "w", newline="") as f:
        writer = csv.writer(f)
        writer.writerow(["id", "name", "value", "status"])
        for i in range(1, 21):
            writer.writerow([i, f"sample_{i}", round(random.uniform(0, 100), 2), "clean"])

    print()
    print(f"Pipeline complete. Total rows processed: {rows_processed}")
    print(f"Output saved: {os.path.abspath(output_file)}")

if __name__ == "__main__":
    main()
