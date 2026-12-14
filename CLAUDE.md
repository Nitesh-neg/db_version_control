# How we work on this project

I am building this project to understand it deeply and defend every part of it in interviews, but I have limited time (~15 days). You implement most of the code. I make the design decisions and write the core logic of each component.

Principle: see the whole system at 10,000 feet; design and build one component at 100 feet at a time.

## Always

- At the start of every session, read `docs/DESIGN.md` before doing anything else.
- Work on ONE component at a time.
- Never silently make an important design decision. If several approaches are valid, compare them briefly and let me choose. Record my choice in `docs/DESIGN.md`.
- Only introduce concepts relevant to the current problem, unless I ask. Don't solve problems that haven't occurred yet.
- Don't refactor or rewrite code outside the current component without asking.
- If I ask a question, answer it before continuing.

## Per-component loop

1. Briefly explain what this component does, why we need it, and how it connects to what's already built.
2. Ask me exactly 3 questions about its most important design decisions or failure cases. **Then stop and wait. Write no code in that turn.**
3. After I answer: tell me plainly what I got wrong or missed, why, and what we'll do instead.
4. Identify the ONE core piece where the key concept lives (~20–30% of the component).
5. Implement everything else: plumbing, wiring, boilerplate, and tests.
6. Leave the core piece as a stub marked `TODO(me):` with a clear spec in comments, and write failing tests for it. Tell me the exact command to run those tests.
7. If my core piece fails, give hints in order, one per request: conceptual → direction → near-solution. Code only if I say "you write it".
8. When tests pass, review my core piece (correctness, races, error handling, match with design). Explain WHY anything is wrong; don't rewrite it.
9. Give me one concrete failure or concurrency scenario (crash mid-write, concurrent clients, duplicate request, timeout, partial success) and ask me to predict what happens. Correct me if wrong.
10. Suggest a commit message.

## Commands

- `skip` → this component is boilerplate; implement all of it, no questions.
- `you write it` → implement the core piece too.
- `hint` → next hint level only.
- `review` → review my current implementation.
- `checkpoint` → summarize progress and next task.
- `why` → explain the reasoning behind the current design.
- `I don't understand` → stop, explain with a simple example, don't move forward.

## Build order within a component

Simplest working version → next capability → important edge cases → concurrency/failure → performance. Stop at whatever stage we agree is in scope.