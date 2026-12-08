# setup-java

Installs a Java Development Kit (JDK) and makes it the one the rest of the job
uses: `java`, `javac` and the other JDK tools go on `PATH`, and `JAVA_HOME`
points at it. It can also install Leiningen, and cache what Maven, Gradle or
Leiningen downloads.

Use this function instead of the `circleci/maven` and `circleci/gradle` orbs.

```yaml
functions:
  setup-java: github.com/circleci-functions/setup-java@<version>

jobs:
  build:
    docker:
      - image: cimg/base:current
    steps:
      - checkout
      - setup-java:
          with:
            distribution: temurin
            java-version: "21"
            cache-dependencies: maven
      - run: ./mvnw verify
```

## Installing a JDK

setup-java looks up the newest build that matches the version you ask for,
downloads it, checks it against the vendor's SHA-256, and unpacks it under
`~/.cache/setup-java`. It then runs the new `java` once, so a JDK that cannot
run on the machine fails this step rather than a later one.

It links `java`, `javac` and every other tool in the JDK's `bin` directory into
a directory already on `PATH`, ahead of any JDK the image ships. Later steps
run them by name, in any shell, without sourcing anything. On Windows there is
one exception, [below](#when-another-jdk-comes-first-on-windows).

### Choosing a distribution

`--distribution` is required. There is no default.

| Distribution | Installs | `--java-package` |
|--------------|----------|------------------|
| `temurin` | [Eclipse Temurin](https://adoptium.net) | `jdk`, `jre` |
| `zulu` | [Azul Zulu](https://www.azul.com/downloads/) | `jdk`, `jre`, `jdk+fx`, `jre+fx`, `jdk+crac`, `jre+crac` |
| `corretto` | [Amazon Corretto](https://aws.amazon.com/corretto/) | `jdk`, `jre` |
| `microsoft` | [Microsoft Build of OpenJDK](https://www.microsoft.com/openjdk) | `jdk` |
| `oracle-openjdk` | [Oracle's OpenJDK builds](https://jdk.java.net) | `jdk` |
| `graalvm` | [Oracle GraalVM](https://www.graalvm.org) | `jdk` |
| `jdkfile` | the JDK archive given by `--jdk-file` | `jdk` |

`+fx` packages include JavaFX. `+crac` packages include
[CRaC](https://openjdk.org/projects/crac/), which lets an app start from a saved
snapshot.

Some distributions take fewer kinds of version than the table below:

- **Corretto** publishes only the newest build of each version, so `21` works
  but an older `21.0.x` does not.
- **Oracle GraalVM** takes a major (`21`), a full version (`21.0.5`) or `latest`.
  It does not take ranges or build numbers. Java 17 is only available by full
  version, such as `17.0.12`. `latest` fails while the newest Java release has
  no GraalVM build yet. It also sets `GRAALVM_HOME`.
- Only **Temurin** installs early-access builds.

### Choosing a version

Pass `--java-version`, `--java-version-file`, or both. One is required.

`--java-version` takes any of:

| Spec | Installs |
|------|----------|
| `21`, `21.0`, `8` | the newest release of that version |
| `21.0.5`, `18.0.1.1` | the newest build of exactly that release |
| `21.0.5+11` | exactly that build |
| `1.8`, `1.8.0_292` | the same, in the old Java 8 notation |
| `>=17 <22`, `17.x` | the newest release in the range |
| `latest` | the newest release |
| `26-ea` | the newest early-access build of 26 (Temurin only) |

`--java-version-file` reads the version from a file:

| File | Read from |
|------|-----------|
| `.java-version` | the first version in the file |
| `.tool-versions` | the `java` line, e.g. `java temurin-21.0.5+11.0.LTS` |
| `.sdkmanrc` | the `java` line, e.g. `java=21.0.5-tem` |

When the file names a distribution, as `temurin-` and `-tem` do above, it must
match `--distribution`. When you pass both flags, the version in the file must
match one of the `--java-version` values, or the step fails.

### Installing a local archive

```yaml
- setup-java:
    with:
      distribution: jdkfile
      jdk-file: ./vendor/jdk-21.0.5.tar.gz
      java-version: "21.0.5"
```

The archive can be a `.tar.gz`, `.tgz` or `.zip`, with the JDK at its top level
or in a single directory inside it. `--java-version` names the version it holds,
and setup-java checks the JDK reports the same major version.

### Several JDKs, and build-tool toolchains

Build tools can compile with one JDK and test with another. Maven and Gradle
call this a toolchain, and find the JDKs by version through variables like
`JAVA_HOME_17_X64`.

Separate versions with commas to install each. The last one becomes the
default:

```yaml
- setup-java:
    with:
      distribution: temurin
      java-version: "17,21"
```

Every JDK installed gets a `JAVA_HOME_<major>_<ARCH>` variable, e.g.
`JAVA_HOME_17_X64` and `JAVA_HOME_21_X64`. To install a JDK only for a
toolchain, without changing which `java` later steps run, set
`make-default-jdk: false`.

### JAVA_HOME

setup-java exports `JAVA_HOME` and the `JAVA_HOME_<major>_<ARCH>` variables
through `$BASH_ENV`, so they reach later steps that run in bash. Steps in
other shells, such as `sh` on Alpine or PowerShell on Windows, still find
`java` and `javac` on `PATH`, but do not see `JAVA_HOME`.

On Windows the paths are written with forward slashes (`C:/Users/...`), which
Git Bash and the JDK both read.

### When another JDK comes first on Windows

On Windows, setup-java never replaces another JDK's `java.exe` to get ahead of
it, since that would break that JDK. If a JDK the image ships comes first on
`PATH` and no directory setup-java can use comes before it, setup-java puts its
own JDK first on `PATH` through `$BASH_ENV` instead, and says so. Bash steps
then run the new JDK. PowerShell and cmd steps still run the image's.

### Caching the install

The JDK is saved to the job cache after it is downloaded, and restored from
there by later jobs, so it is only downloaded once per version and platform.
`--cache=false` turns this off. A `jdkfile` install is never cached: the
archive is already on the machine.

Oracle replaces a GraalVM major's newest build in place, so a GraalVM install
asked for by major is cached by the build's checksum. When Oracle publishes a
new build, the next job downloads it.

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--distribution` | required | `temurin`, `zulu`, `corretto`, `microsoft`, `oracle-openjdk`, `graalvm`, or `jdkfile` to install `--jdk-file` |
| `--java-version` | | Version to install, as above. Comma-separated to install several; the last is the default |
| `--java-version-file` | | File to read the version from: `.java-version`, `.tool-versions` or `.sdkmanrc` |
| `--java-package` | `jdk` | `jdk`, `jre`, or a variant such as `jdk+fx`; which ones depends on the distribution |
| `--architecture` | the machine's | `x64`, `x86`, `aarch64`, `armv7`, `ppc64le`, `ppc64`, `riscv64` or `s390x`. `amd64` and `arm64` work too |
| `--jdk-file` | | JDK archive to install, with `--distribution jdkfile` |
| `--lein-version` | | Leiningen release to install, such as `2.13.1`. See [Installing Leiningen](#installing-leiningen) |
| `--make-default-jdk` | `true` | Make this JDK the one `java`, `javac` and `JAVA_HOME` resolve to. `false` installs it only for toolchains |
| `--cache` | `true` | Restore the JDK from the job cache, and save it after a download |
| `--cache-dependencies` | | Also cache what `maven`, `gradle` or `lein` downloads. See [Caching dependencies](#caching-dependencies) |
| `--cache-dependency-path` | | Build files to key the dependency cache on, instead of the build tool's own |
| `--cache-path` | | Folders to cache instead of the build tool's own |
| `--cache-read-only` | `false` | Restore the dependency cache, but do not save it |

## Installing Leiningen

Maven and Gradle projects carry a wrapper that installs the build tool.
Leiningen has none, so setup-java installs it: `--lein-version` takes an exact
release and puts `lein` on `PATH`.

```yaml
jobs:
  test:
    docker:
      - image: cimg/base:current
    steps:
      - checkout
      - setup-java:
          with:
            distribution: temurin
            java-version: "21"
            lein-version: "2.13.1"
            cache-dependencies: lein
      - run: lein test
```

setup-java fetches the `lein` script from the release's tag on
[Codeberg](https://codeberg.org/leiningen/leiningen), where Leiningen is
published, and fails unless the script names that release. It downloads the
release's standalone jar from Codeberg, or from GitHub for a release Codeberg
doesn't have, and checks it against the SHA-256 in the script. It then runs
`lein version` on the new JDK, so a broken install fails this step.

A release, not a branch, because the script on a branch can change under a
job. On 1 December 2026 the script on upstream's `stable` branch named release
2.13.1 but carried 2.12.0's checksum, which broke every job that installed
Leiningen from it.

The `lein` on `PATH` is a small wrapper that sets `LEIN_JAR` to the jar
setup-java checked, so Leiningen never downloads a jar of its own. A `LEIN_JAR`
the job sets itself still wins. Leiningen runs the `java` on `PATH`, which is
why `--lein-version` needs `--make-default-jdk`.

Leiningen is cached like the JDK, and `--cache=false` turns that off too.

- **Linux and macOS:** `lein` is a bash script, so the machine needs bash. On
  Alpine, `apk add bash` first; without it the step fails before downloading
  anything.
- **Windows:** setup-java installs `lein.bat` for cmd and PowerShell, and
  `lein` for Git Bash.

## Caching dependencies

`--cache-dependencies maven`, `--cache-dependencies gradle` or
`--cache-dependencies lein` caches what the build tool downloads. setup-java
restores the cache when it runs, and saves it at the end of the job if the job
succeeds, so a failed build never saves a half-finished download.

| Build tool | Folders cached | Key built from |
|------------|----------------|----------------|
| `maven` | `~/.m2/repository` | `**/pom.xml`, `**/.mvn/wrapper/maven-wrapper.properties`, `**/.mvn/extensions.xml` |
| | `~/.m2/wrapper/dists` | `**/.mvn/wrapper/maven-wrapper.properties` |
| `gradle` | `~/.gradle/caches` | `**/*.gradle*`, `**/gradle.properties`, `**/gradle-wrapper.properties`, `gradle/*.versions.toml`, `**/versions.properties`, `buildSrc/**/Versions.kt`, `buildSrc/**/Dependencies.kt` |
| | `~/.gradle/wrapper` | `**/gradle-wrapper.properties` |
| `lein` | `~/.m2/repository` | `**/project.clj`, `**/profiles.clj` |

The build files are found under the step's working directory, so run the step
in the project's directory. The key is a hash of their names and contents, so
it changes when the dependencies do. It also carries a hash of the folders
cached, since a cache restores to the paths it was saved from: jobs whose home
directory differs, such as one image running as `root` and another as
`circleci`, keep separate caches. When nothing is cached under the exact
key yet, the newest cache for the same build tool is restored instead, and only
what changed is downloaded. The wrapper is cached on its own, so it survives
changes to the build files. A project with no wrapper skips that cache, but one
with no build files at all fails the step.

Gradle's folders follow `$GRADLE_USER_HOME` when it is set.

Leiningen downloads into Maven's local repository, so `lein` caches the same
folder as `maven`, keyed on `project.clj` instead. To install Leiningen too,
see [Installing Leiningen](#installing-leiningen).

| Flag | What it does |
|------|--------------|
| `--cache-dependency-path` | Build files to key the cache on, as globs relative to the working directory, e.g. `backend/**/pom.xml` or `./backend/pom.xml`, or absolute paths under it. Separate several with commas |
| `--cache-path` | Folders to cache instead of the defaults. `~` is the home directory |
| `--cache-read-only` | Restore the cache, but do not save it |

### Caching without installing a JDK

On an image that already has Java, such as `cimg/openjdk`, the
`cache-dependencies` command caches without installing anything. It takes
`--build-tool maven`, `--build-tool gradle` or `--build-tool lein`, and the
three flags above.

```yaml
functions:
  setup-java: github.com/circleci-functions/setup-java@<version>

jobs:
  build:
    docker:
      - image: cimg/openjdk:21.0
    steps:
      - checkout
      - setup-java/cache-dependencies:
          with:
            build-tool: gradle
      - run: ./gradlew build
```

A Leiningen project works the same way, on an image that has Leiningen, such
as `cimg/clojure`:

```yaml
jobs:
  test:
    docker:
      - image: cimg/clojure:1.12.6-openjdk-21.0
    steps:
      - checkout
      - setup-java/cache-dependencies:
          with:
            build-tool: lein
      - run: lein test
```

## Outputs

Later steps in the job can read what setup-java installed, in any shell and as
a flag of another function. Give the step an `id` and read an output with
`${{ steps.<id>.outputs.<name> }}`. `JAVA_HOME` itself only reaches bash steps.

| Output | Type | Set by | Holds |
|--------|------|--------|-------|
| `version` | string | `setup-java` | The exact JDK version installed, such as `21.0.5+11`, not the `21`, range or `latest` you asked for |
| `java-home` | string | `setup-java` | The JDK's home directory, the same value as `JAVA_HOME` |
| `distribution` | string | `setup-java` | The distribution installed, such as `temurin` |

They describe the JDK that `java` and `JAVA_HOME` resolve to. When
`--java-version` installs several, that is the last one. With
`make-default-jdk: false` no JDK becomes the default, so they describe the last
JDK installed. With `--distribution jdkfile`, `distribution` is `jdkfile`, and
`version` is the version the archive reports. `cache-dependencies` sets no
outputs.

The version is useful in a cache key:

```yaml
- setup-java:
    id: java
    with:
      distribution: temurin
      java-version: "21"
- restore_cache:
    keys:
      - build-{{ arch }}-${{ steps.java.outputs.version }}-{{ checksum "pom.xml" }}
- run: echo "Building with JDK ${{ steps.java.outputs.version }} from ${{ steps.java.outputs.java-home }}"
```

## Platform support

setup-java runs on Linux, macOS and Windows.

On Linux it detects whether the system uses glibc (Ubuntu, Debian, RHEL and
most others) or musl (Alpine), and installs a build for that C library.

Which builds exist depends on the distribution, the version and the
architecture. For musl (Alpine):

| Distribution | musl builds |
|--------------|-------------|
| `temurin` | x64, aarch64 |
| `zulu` | x64, aarch64, but not the `+fx` packages |
| `corretto` | x64, aarch64 |
| `microsoft` | x64, Java 11 and 17 only |
| `oracle-openjdk`, `graalvm` | none |

Temurin also publishes no Java 8 for Apple silicon. When there is no build for
the machine, the step fails and says so.
