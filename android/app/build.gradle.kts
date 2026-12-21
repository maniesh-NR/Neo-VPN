plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "ai.neovpn.app"
    compileSdk = 34

    defaultConfig {
        applicationId = "ai.neovpn.app"
        minSdk = 26
        targetSdk = 34
        versionCode = 1
        versionName = "0.1.0"
    }

    compileOptions {
        sourceCompatibility = org.gradle.api.JavaVersion.VERSION_17
        targetCompatibility = org.gradle.api.JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
}

dependencies {
    implementation("androidx.core:core-ktx:1.13.1")
    // Official WireGuard tunnel library — wired in phase P3
    // (see docs/ROADMAP.md):
    // implementation("com.wireguard.android:tunnel:1.0.20230706")
}
