plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "com.parewes.uniconnect"
    compileSdk = 35

    defaultConfig {
        applicationId = "com.parewes.uniconnect"
        minSdk = 24
        targetSdk = 34
        versionCode = 1
        versionName = "1.0.0"
        ndk { abiFilters += listOf("arm64-v8a") }
    }

    signingConfigs {
        // Общий ключ, лежит в репозитории: APK из GitHub Actions всегда подписан одинаково,
        // поэтому новая версия ставится поверх старой. Для магазина приложений нужен свой ключ.
        create("uniconnect") {
            storeFile = file("../uniconnect.keystore")
            storePassword = "uniconnect"
            keyAlias = "uniconnect"
            keyPassword = "uniconnect"
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            signingConfig = signingConfigs.getByName("uniconnect")
        }
        debug {
            signingConfig = signingConfigs.getByName("uniconnect")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }

    packaging {
        jniLibs { useLegacyPackaging = true }
    }

    lint {
        checkReleaseBuilds = false
        abortOnError = false
    }
}

dependencies {
    implementation(files("libs/ucmobile.aar"))
    implementation("androidx.webkit:webkit:1.12.1")
    implementation("com.google.zxing:core:3.5.3")
}
