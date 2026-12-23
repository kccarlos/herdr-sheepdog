---
kind: fixed
weight: minor
product: computer
---
A model request that breaks off or gets no answer is no longer taken for "too many requests" when its network address happens to hold "429". When there is no answer, Sheepdog now tries its backup model, as it should.
