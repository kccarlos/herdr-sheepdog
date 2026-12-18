---
kind: better
weight: minor
product: computer
docs: models
---
The daemon now remembers a voice model for each provider: AI Studio, Vertex AI and GPT-Live each keep their own, and `PUT /api/voice/provider` takes an optional `model`, checked against that provider's list. Gemini Live on Vertex AI now also defaults to gemini-live-1.
