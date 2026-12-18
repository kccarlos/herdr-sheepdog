---
kind: better
weight: minor
product: computer
docs: models
---
The daemon now remembers a voice model for each provider: AI Studio, Vertex AI and GPT-Live each keep their own, and the voice switch takes an optional model, which must be on that provider's list. Gemini Live on Vertex AI now also defaults to gemini-live-1.
