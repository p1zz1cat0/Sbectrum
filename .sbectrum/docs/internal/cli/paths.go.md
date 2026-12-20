<!-- sbectrum:overview -->

Shared CLI path and target handling for workspace commands. `collectTargets` reads positional arguments, `-` placeholders, and piped stdin lines while skipping empty lines. `resolveInputPath` and `resolveWherePaths` normalize CWD-relative, repo-root-relative, and absolute inputs to repository-relative POSIX paths. `relPOSIX` and `relFromAbs` format workspace outputs relative to CWD, and `sanitizeWorkspacePaths` replaces workspace absolute paths in error text with CWD-relative POSIX paths.

<!-- sbectrum:notes -->
