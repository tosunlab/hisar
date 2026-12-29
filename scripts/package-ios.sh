#!/usr/bin/env bash
# Archives the iPhone app for App Store Connect with its release version, and exports the IPA to upload.
#
#   scripts/package-ios.sh <patch|minor|major|MAJOR.MINOR.PATCH>
#
# The iPhone app has its own releases, tagged ios-MAJOR.MINOR.PATCH like the other apps. patch, minor and major bump the
# newest ios-* tag; an explicit version must be newer than it (the first release names one: it must also be newer than
# every build App Store Connect already has). CFBundleShortVersionString is the version and CFBundleVersion is the build
# number scripts/get-build-number.sh derives from it (0.2.1 -> 2001), the same for the app and each of its extensions, so
# each release has exactly one build and its number grows with every release. App Store Connect takes no -label.
#
# It refuses a working tree with changes (the archive must be a commit), rebuilds HisarKit.xcframework from that commit,
# and checks the versions in the archive. Archiving needs the Apple Distribution certificate and the App Store
# profiles (docs/docs/apps/ios.md). Archives made any other way fail: project.yml refuses an archive without
# HISAR_RELEASE_VERSIONED=YES, which only this script sets.
#
# Writes mobile/build/ios-release/<version>/Hisar.xcarchive and Hisar.ipa, then prints how to upload and tag the release.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

fail() { echo "package-ios: $*" >&2; exit 1; }
# isNewer A B: whether version A is newer than version B (both MAJOR.MINOR.PATCH).
isNewer() { [ "$1" != "$2" ] && [ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | tail -n 1)" = "$1" ]; }

request=${1:?usage: package-ios.sh <patch|minor|major|MAJOR.MINOR.PATCH>}

previousTag=$(git tag --list 'ios-*' | grep -E '^ios-(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' | sort -V | tail -n 1 || true)
previousVersion=${previousTag#ios-}

case "$request" in
  patch | minor | major)
    [ -n "$previousTag" ] || fail "there is no ios-* tag yet: name the first version, newer than every build App Store Connect has"
    IFS=. read -r major minor patch <<< "$previousVersion"
    case "$request" in
      patch) version="$major.$minor.$((patch + 1))" ;;
      minor) version="$major.$((minor + 1)).0" ;;
      major) version="$((major + 1)).0.0" ;;
    esac
    ;;
  *-*) fail "App Store Connect takes no -label: $request" ;;
  *) version=$request ;;
esac

buildNumber=$(bash scripts/get-build-number.sh "$version")
if [ -n "$previousTag" ] && ! isNewer "$version" "$previousVersion"; then
  fail "$version is not newer than the previous release $previousTag"
fi
tag="ios-$version"
git rev-parse -q --verify "refs/tags/$tag" > /dev/null && fail "the tag $tag exists"
[ -z "$(git status --porcelain)" ] || fail "the working tree has changes; commit them so the archive matches a commit"
branch=$(git symbolic-ref -q --short HEAD || echo "a detached HEAD")
[ "$branch" = main ] || echo "package-ios: warning: archiving from $branch, not main" >&2

output="$root/mobile/build/ios-release/$version"
archive="$output/Hisar.xcarchive"
rm -rf "$output"
mkdir -p "$output"

echo "package-ios: Hisar $version (build $buildNumber) from $(git rev-parse --short HEAD)"
make build-ios-framework

xcodebuild archive \
  -project mobile/ios/Hisar.xcodeproj \
  -scheme Hisar \
  -configuration Release \
  -destination generic/platform=iOS \
  -archivePath "$archive" \
  MARKETING_VERSION="$version" \
  CURRENT_PROJECT_VERSION="$buildNumber" \
  HISAR_RELEASE_VERSIONED=YES \
  -quiet

# The app and every extension in it must carry the same version and build, or App Store Connect rejects the upload. Each
# bundle signs with the App Store profile named after its target (TeamSigning in project.yml), so the export's profiles
# come from the archive too, and a new extension needs no change here.
application="$archive/Products/Applications/Hisar.app"
[ -d "$application" ] || fail "the archive has no Hisar.app"
provisioningProfiles=""
for bundle in "$application" "$application"/PlugIns/*.appex; do
  plist="$bundle/Info.plist"
  [ -f "$plist" ] || fail "the archive has no $plist"
  [ "$(plutil -extract CFBundleShortVersionString raw "$plist")" = "$version" ] || fail "$plist does not have version $version"
  [ "$(plutil -extract CFBundleVersion raw "$plist")" = "$buildNumber" ] || fail "$plist does not have build $buildNumber"
  bundleIdentifier=$(plutil -extract CFBundleIdentifier raw "$plist")
  targetName=$(basename "$bundle"); targetName=${targetName%.*}
  provisioningProfiles+="    <key>$bundleIdentifier</key><string>$targetName App Store</string>
"
done

team=$(sed -n 's/^DEVELOPMENT_TEAM = //p' mobile/ios/Configuration/Signing.xcconfig)
[ -n "$team" ] || fail "Configuration/Signing.xcconfig has no DEVELOPMENT_TEAM"

exportOptions="$output/ExportOptions.plist"
cat > "$exportOptions" << EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>method</key><string>app-store-connect</string>
  <key>destination</key><string>export</string>
  <key>teamID</key><string>$team</string>
  <key>signingStyle</key><string>manual</string>
  <key>signingCertificate</key><string>Apple Distribution</string>
  <key>provisioningProfiles</key>
  <dict>
$provisioningProfiles  </dict>
  <key>manageAppVersionAndBuildNumber</key><false/>
  <key>uploadSymbols</key><true/>
</dict>
</plist>
EOF

xcodebuild -exportArchive -archivePath "$archive" -exportPath "$output" -exportOptionsPlist "$exportOptions" -quiet
ipa="$output/Hisar.ipa"
[ -f "$ipa" ] || fail "the export wrote no $ipa"

cat << EOF

Hisar $version (build $buildNumber): $ipa

Upload it with Transporter, or open the archive in Xcode's Organizer and choose Distribute App:
  open "$archive"
After App Store Connect accepts it, tag the release so the next one counts from it:
  git tag $tag $(git rev-parse --short HEAD) && git push origin $tag
EOF
