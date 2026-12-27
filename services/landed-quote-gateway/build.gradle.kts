plugins {
    kotlin("jvm") version "2.1.0"
    application
}

group = "tt.landedtt"
version = "1.0.0"

repositories {
    mavenCentral()
}

dependencies {
    implementation("com.google.code.gson:gson:2.11.0")

    testImplementation(kotlin("test-junit5"))
    testImplementation("org.junit.jupiter:junit-jupiter:5.11.4")
    testRuntimeOnly("org.junit.platform:junit-platform-launcher")
}

kotlin {
    jvmToolchain(21)
}

application {
    mainClass.set("tt.landedtt.gateway.MainKt")
    applicationName = "landed-quote-gateway"
}

tasks.test {
    useJUnitPlatform()
    testLogging {
        events("passed", "failed", "skipped")
    }
}

tasks.jar {
    manifest {
        attributes["Main-Class"] = "tt.landedtt.gateway.MainKt"
        attributes["Implementation-Version"] = project.version
    }
}
