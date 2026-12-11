# Changelog

All notable changes to setup-java will be documented in this file. Each release's section is added
by its release PR (see [RELEASE.md](RELEASE.md)) and becomes its GitHub release notes.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.6.0] - 2026-12-11

### What's Changed
* Publish the installed JDK as step outputs by @mangyau in https://github.com/circleci-functions/setup-java/pull/21


**Full Changelog**: https://github.com/circleci-functions/setup-java/compare/v0.5.0...v0.6.0

## [0.5.0] - 2026-12-02

### What's Changed
* Fix the README by @stiyyagura0901 in https://github.com/circleci-functions/setup-java/pull/16
* Install Leiningen with --lein-version by @stiyyagura0901 in https://github.com/circleci-functions/setup-java/pull/19


**Full Changelog**: https://github.com/circleci-functions/setup-java/compare/v0.4.0...v0.5.0

## [0.4.0] - 2026-11-19

### What's Changed
* Say to use setup-java instead of the circleci/maven and circleci/gradle orbs by @mangyau in https://github.com/circleci-functions/setup-java/pull/10
* Publish a pre-release from a branch with a pipeline parameter by @stiyyagura0901 in https://github.com/circleci-functions/setup-java/pull/12
* PIE-363: Cache Leiningen dependencies by @stiyyagura0901 in https://github.com/circleci-functions/setup-java/pull/14
* Fix dependency cache keys for different homes and ./ paths by @stiyyagura0901 in https://github.com/circleci-functions/setup-java/pull/15


**Full Changelog**: https://github.com/circleci-functions/setup-java/compare/v0.3.0...v0.4.0

## [0.3.0] - 2026-10-23

### What's Changed
* Stop passing a GitHub token to CI to download the toolkit by @stiyyagura0901 in https://github.com/circleci-functions/setup-java/pull/6
* PIE-189: Cache Maven and Gradle dependencies by @mangyau in https://github.com/circleci-functions/setup-java/pull/5


**Full Changelog**: https://github.com/circleci-functions/setup-java/compare/v0.2.0...v0.3.0

## [0.2.0] - 2026-10-16

### What's Changed
* PIE-189: Add Zulu, Corretto, Microsoft, Oracle OpenJDK and GraalVM by @mangyau in https://github.com/circleci-functions/setup-java/pull/3


**Full Changelog**: https://github.com/circleci-functions/setup-java/compare/v0.1.0...v0.2.0

## [0.1.0] - 2026-10-13

The first release: installs Eclipse Temurin JDKs, or a JDK from a local archive, on Linux (glibc
and musl), macOS and Windows.
