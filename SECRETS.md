# GitHub Secrets Configuration for MultiVPN

This document describes the GitHub Secrets required for signing and releasing the MultiVPN Android app.

## Required Secrets

The following secrets must be added to the repository settings (Settings > Secrets > Actions > New repository secret):

### 1. ANDROID_KEYSTORE_BASE64
- **Type**: Base64-encoded string
- **Description**: The full Android keystore file encoded in base64. This contains the signing key certificate and key.
- **How to generate**:
  ```bash
  # Create a debug keystore (for release, use your own key)
  keytool -genkey -alias ANDROIDKEY -keyalg RSA -keysize 2048 \
    -validity 9125 -keystore keystore.jks -storepass password -keypass password \
    -dname "cn=MultiVPN, o=MultVPN, c=US"

  # Encode to base64
  base64 -w0 keystore.jks
  ```
- **Note**: For production releases, use your own signing key, not the debug key.

### 2. ANDROID_STORE_PASSWORD
- **Type**: Plain text string
- **Description**: The keystore password (storePassword) used to load the keystore.

### 3. ANDROID_KEY_ALIAS
- **Type**: Plain text string
- **Description**: The key alias within the keystore that identifies the signing key.

### 4. ANDROID_KEY_PASSWORD
- **Type**: Plain text string
- **Description**: The key password (keyPassword) for the specific signing key alias.

## Secret Usage in Workflows

### build-debug.yml
- No signing secrets required (builds debug APK without code signing)

### release.yml
The release workflow uses these secrets in the "Configure Gradle signing" step:

1. The `ANDROID_KEYSTORE_BASE64` secret is decoded from base64 and written to `~/.android/keystore.jks`
2. The `ANDROID_STORE_PASSWORD`, `ANDROID_KEY_ALIAS`, and `ANDROID_KEY_PASSWORD` are written to `app/gradle/local.properties`
3. These values are also passed as environment variables to the `assembleRelease` Gradle task

## Security Best Practices

1. **Rotate keys regularly**: Update your signing key before the 9125-day validity period expires
2. **Limit access**: Only grant repository collaborators the minimum needed permissions
3. **Monitor usage**: Review access logs for the secrets
4. **Do not commit keystore files**: The workflow decodes the keystore at runtime and cleans up after signing
5. **Backup securely**: Keep a secure backup of your keystore separate from GitHub

## Troubleshooting

### Common issues:

1. **Keystore corrupted**: Ensure the base64-encoded keystore is complete and not truncated
2. **Password mismatches**: Verify ANDROID_STORE_PASSWORD and ANDROID_KEY_PASSWORD match the keystore
3. **Alias not found**: Ensure ANDROID_KEY_ALIAS matches an alias in the keystore
4. **Release build fails**: Check that all four secrets are set correctly and have the right values

## Generating a New Keystore

To generate a new production keystore:

```bash
keytool -genkey -v -alias ANDROIDKEY -keyalg RSA -keysize 2048 \
  -validity 9125 -keystore multvpn-keystore.jks -dname "cn=MultiVPN, o=MultVPN, c=US"

# Encode for GitHub Secrets
base64 -w0 multvpn-keystore.jks > ANDROID_KEYSTORE_BASE64_VALUE

# Set the other secrets
ANDROID_STORE_PASSWORD=your_store_password
ANDROID_KEY_ALIAS=ANDROIDKEY
ANDROID_KEY_PASSWORD=your_key_password
```