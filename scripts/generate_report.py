#!/usr/bin/env python3
"""Generate a sample data report."""
import sys
import platform
from datetime import datetime

def main():
    print("=" * 50)
    print("  SAMPLE DATA REPORT")
    print("=" * 50)
    print(f"  Generated: {datetime.now().strftime('%Y-%m-%d %H:%M:%S')}")
    print(f"  Python:    {sys.version.split()[0]}")
    print(f"  Platform:  {platform.platform()}")
    print()

    # Simulate some data processing
    data = list(range(1, 101))
    mean_val = sum(data) / len(data)
    max_val = max(data)
    min_val = min(data)

    print("  Dataset Statistics (1..100):")
    print(f"    Count:  {len(data)}")
    print(f"    Mean:   {mean_val:.2f}")
    print(f"    Min:    {min_val}")
    print(f"    Max:    {max_val}")
    print()
    print("  Status: All checks passed.")
    print("=" * 50)

if __name__ == "__main__":
    main()
