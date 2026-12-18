"""Thin ASGI entrypoint for uvicorn (e.g. `uvicorn app:app --host 0.0.0.0 --port 8082`)."""

from src.interfaces.http.fastapi_app import create_app

app = create_app()
