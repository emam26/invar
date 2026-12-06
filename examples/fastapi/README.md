# FastAPI test target

Run from the repository root in a Python 3.11+ virtual environment.

```sh
python -m pip install -r examples/fastapi/requirements.txt
python -m uvicorn app:app --app-dir examples/fastapi --host 127.0.0.1 --port 8080
```

In another terminal, run `invar init --output local.yaml`, `invar doctor local.yaml` and `invar run local.yaml`. The example processes synthetic fulfillment events synchronously, ignoring duplicate event IDs and retaining the newest revision. All generated schedules should pass. Use one worker because this example keeps test state in memory.

If port 8080 is busy, choose a free `--port` and update `target` in `local.yaml`.
