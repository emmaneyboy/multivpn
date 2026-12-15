plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("com.google.devtools.build.android.androide GradlePlugin")
}

android {
    namespace = "com.multvpn"
    compileSdk = 34

    defaultConfig {
        applicationId = "com.multvpn"
        minSdk = 24
        targetSdk = 34
        versionCode = 1
        versionName = "1.0"
    }

    buildFeatures {
        compose = true
    }

    composeOptions {
        kotlinCompilerExtensionVersion = "1.5.5"
        animateDraws = true
    }

    kotlinOptions {
        kotlinCompilerVersion = "1.9.0"
        jvmTarget = "1.8"
    }

    packagingOptions {
        resources.excludes += "/META-INF/*-kotlin.stamp"
    }
}

dependencies {

    // Material 3
    implementation("androidx.material3:material3:1.2.0")

    // Compose BOM - Bill of Materials
    implementation(platform("androidx.compose:compose-bom:2024.05.00"))

    // Compose core
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-tooling-preview")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.animation:animation")
    implementation("androidx.compose.ui:ui-graphics")

    // Compose lifecycle
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.8.0")
    implementation("androidx.lifecycle:lifecycle-livedata-ktx:2.8.0")
    implementation("androidx.lifecycle:lifecycle-viewmodel-ktx:2.8.0")

    // Activity
    implementation("androidx.activity:activity-compose:1.8.1")
    implementation("androidx.core:core-ktx:1.13.0")

    // Gson for JSON
    implementation("com.google.code.gson:gson:2.10.1")

    // AndroidX premium
    implementation("androidx.preference:preference:1.2.1")

    // OkHttp for network
    implementation("com.squareup.okhttp3:okhttp:4.12.0")

    // Coroutines
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.8.0")

    // Test
    testImplementation("junit:junit:4.13.2")
    androidTestImplementation("androidx.test.ext:junit:1.1.5")
    androidTestImplementation("androidx.test.espresso:espresso-core:3.5.1")
}