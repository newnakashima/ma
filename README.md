# Matrix Architecture

English | [日本語](README.ja.md)

Matrix Architecture is a way of structuring code that assumes AI agents will read and write it. Code is divided into vertical slices by feature instead of by technical layer, so that the context needed for one change stays within one slice.

The name comes from its two axes: vertical capabilities crossed by horizontal reusables.

This repository contains an [Agent Skill](https://agentskills.io/) that guides AI coding agents in designing, implementing, migrating, and reviewing code with this architecture.

## Concepts

- **Capability**: a vertical slice that provides one operation as its caller sees it, such as `create-order` or `cancel-order`.
- **Reusable**: cross-cutting code called from multiple capabilities, such as logging, authorization, shared domain logic, and pure helper functions.
- **Adapter**: thin code that connects a Web API, CLI, MCP server, scheduled job, or other trigger to a capability.
- **Matrix**: the mapping between capabilities and reusables, derived from the code. It shows what each capability depends on and which capabilities a change to a reusable affects.

## Principles

- **Minimize what an agent has to read.** When a decision about splitting modules or adding an abstraction is unclear, ask whether it reduces the files and lines an agent must read to change the capability.
- **Write each capability as one procedure.** Reading its implementation from top to bottom should be enough to understand what it does.
- **Standardize only the entry point.** Every capability declares its name, description, input, output, errors, required permission, and the data it reads and writes. Its internal structure is free to differ from the others.
- **Keep duplication unless there is a reason to share.** Extract a reusable when changing only one copy would cause a bug. Technical logic applied uniformly across the codebase and pure general-purpose helpers may also be shared. Looking similar alone is not a reason to share.
- **Do not call one capability from another.** Adapters call capabilities, and capabilities call reusables.
- **Test from the entry point.** Verify return values and side effects against real external environments or working substitutes, and avoid mocks wherever possible.

## Trade-off

Localizing the context of code makes coupling through data harder to see in the code structure. A database change can cause inconsistencies between capabilities that never call each other. How to detect these inconsistencies and handle migrations depends on your toolchain.

## Installation

Clone the repository and copy the `matrix-architecture` directory into your agent's skills directory (for example, `~/.agents/skills/` for user-wide use or `.agents/skills/` in a single project; check your agent's documentation for the exact path).

```bash
git clone https://github.com/newnakashima/ma.git
mkdir -p ~/.agents/skills
cp -R ma/matrix-architecture ~/.agents/skills/
```

## Usage

The skill applies only to projects that have adopted Matrix Architecture or are considering it. To adopt it, state so in your project's agent instructions file (such as `AGENTS.md`) or `README.md`:

```markdown
This project uses Matrix Architecture. Follow the matrix-architecture skill when designing, implementing, or reviewing code.
```

You can also ask your agent directly to follow the `matrix-architecture` skill (or invoke it by name if your agent supports explicit skill invocation).

## Contents

- [`matrix-architecture/SKILL.md`](matrix-architecture/SKILL.md): the design rules, workflows, and completion checklist
- [`matrix-architecture/design/`](matrix-architecture/design/): shared data, implicitly applied reusables, and testing
- [`matrix-architecture/setup/`](matrix-architecture/setup/): entry point declarations, adapters, matrix generation, dependency checks, and migration
- [`matrix-architecture/examples/typescript/`](matrix-architecture/examples/typescript/): a runnable TypeScript example of `create-order`
- [`matrix-architecture/examples/go/`](matrix-architecture/examples/go/): a runnable Go example of `create-order`
