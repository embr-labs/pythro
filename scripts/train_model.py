#!/usr/bin/env python3
"""Simulate a model training run and save metrics."""
import time
import random
import os
import json

def main():
    output_dir = os.path.join(os.path.dirname(__file__), "..", "output")
    os.makedirs(output_dir, exist_ok=True)
    output_file = os.path.join(output_dir, "training_metrics.json")

    print("Initializing model training...")
    print()

    epochs = 5
    model_type = "RandomForestClassifier"
    features = 42
    samples = 10000
    metrics = []

    print(f"  Model:      {model_type}")
    print(f"  Features:   {features}")
    print(f"  Samples:    {samples}")
    print(f"  Epochs:     {epochs}")
    print()

    for epoch in range(1, epochs + 1):
        train_loss = random.uniform(0.5, 2.0) / epoch
        val_acc = min(0.6 + (epoch * 0.08), 0.95)
        print(f"  Epoch {epoch}/{epochs} — loss: {train_loss:.4f} — val_acc: {val_acc:.4f}")
        metrics.append({"epoch": epoch, "loss": round(train_loss, 4), "val_acc": round(val_acc, 4)})
        time.sleep(0.4)

    print()
    print("Training complete.")
    print(f"  Final accuracy: {val_acc:.4f}")

    with open(output_file, "w") as f:
        json.dump({"model": model_type, "metrics": metrics}, f, indent=2)

    print(f"  Metrics saved: {os.path.abspath(output_file)}")

if __name__ == "__main__":
    main()
