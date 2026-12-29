# Migrating from an Existing Codebase

During migration, old and new structures coexist. Keep the codebase working even if migration pauses at any point, and make it clear which structure applies where.

## Contents

- Choosing Which Feature to Migrate
- Rules During Coexistence
- Preserving Behavior
- Previously Shared Code
- Cutover
- Tracking Progress
- Parts Left Unmigrated

## Choosing Which Feature to Migrate

Pick the first feature using these criteria:

- It will continue to change. Migrating static code yields no benefit from narrower context.
- Its behavior can be verified from the outside.
- It shares little code with other features.

Do not start with the most complex feature. Entry point declarations and test setups often evolve while migrating the first few features.

## Rules During Coexistence

| Call Direction | Policy |
|---|---|
| Legacy entry point -> Capability | Allowed. Treat the legacy entry point as an adapter. |
| Capability -> Legacy shared code | Allowed only if it meets reusable criteria; move it to the reusables directory. |
| Capability -> Legacy service layer, etc. | Forbidden. Inline the needed logic into the procedure. |
| Legacy service layer, etc. -> Capability | Forbidden. Either include the caller in the migration or keep the needed logic on the legacy side. |

A capability that merely delegates to a legacy service layer does not shrink the context an agent has to read.

During migration, both legacy code and new capabilities may write to the same tables. Identify the invariants upheld by legacy code before migrating.

## Preserving Behavior

Do not change behavior while migrating. Pin the current behavior—including undesirable quirks—with tests invoked from the outside, covering implicit behavior such as middleware and DB triggers.

Do all inlining and cleanup while those tests execute the new procedure. Tests passing through legacy code do not verify the new procedure.

Record any bugs discovered during migration and fix them in a separate change afterward. Mixing migration and bug fixes makes it hard to tell why a test failed.

Delete legacy code for a migrated feature immediately once cut over. Leaving two copies of the same logic makes it unclear which one to edit.

## Previously Shared Code

Being shared in the legacy codebase is not a reason to make something a reusable. Re-evaluate it against "Duplicate or Reusable?":

- **Logic where changing only one copy causes a bug**: Move it to reusables and use it from both migrated and unmigrated features.
- **Other shared code with feature-specific branches or flags**: Inline only the slice needed by the target feature into its procedure. Leave the original until other features stop using it.
- **Generic repositories or base classes**: Expand them into the actual queries and logic executed, and inline only what is used.

When unsure, inspect git history. Code that accumulated branches to isolate changes for one feature from another is better inlined as duplication.

## Cutover

- Perform cutover at the entry point so it can be reverted quickly.
- For read-only features, you can run both old and new implementations and compare their results.
- For mutating features, never run both in parallel against the same state—that performs the operation twice. Compare persisted state in a test environment instead.
- If data shape changes are needed, separate them from the feature migration.

## Tracking Progress

Agents imitate surrounding code. While significant legacy structure remains, document in `CLAUDE.md` or `AGENTS.md` what to follow:

- Write new features as capabilities.
- Make small fixes in unmigrated features using their existing structure—do not opportunistically migrate during a fix.
- List what has been migrated and which feature is next.

Enable dependency checks incrementally for migrated areas.

## Parts Left Unmigrated

Features with no planned changes may remain in the legacy structure. Record explicitly that you chose not to migrate them so readers can tell intentional decisions apart from an incomplete migration.
