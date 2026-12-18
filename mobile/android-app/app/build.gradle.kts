import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "app.fischglas.android"
    compileSdk = 35

    defaultConfig {
        applicationId = "app.fischglas.android"
        minSdk = 26
        targetSdk = 35
        versionCode = 1
        versionName = "0.1.0-fischglas.1"
    }

    buildTypes {
        debug {
            isMinifyEnabled = false
        }
        release {
            isMinifyEnabled = false
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    sourceSets {
        getByName("main") {
            // Reutiliza directamente mobile/www (sincronizado desde ui/app/frontend) como assets web offline.
            assets.srcDirs("../../www")
        }
    }

    packaging {
        jniLibs {
            // Necesario en Android 10+ para ejecutar libfischglas.so directamente desde nativeLibraryDir
            // (AGP inyecta automáticamente android:extractNativeLibs="true" en el manifest final).
            useLegacyPackaging = true
            // libfischglas.so ya llega sin símbolos desde Go (-ldflags="-s -w").
            keepDebugSymbols += "**/libfischglas.so"
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_17)
    }
}

dependencies {
    implementation("androidx.appcompat:appcompat:1.7.0")
    implementation("androidx.activity:activity-ktx:1.9.3")
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.media:media:1.7.0")
}
