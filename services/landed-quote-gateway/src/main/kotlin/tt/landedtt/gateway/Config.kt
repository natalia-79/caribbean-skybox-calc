package tt.landedtt.gateway

import java.time.Duration

/** Runtime configuration read from environment variables. */
data class Config(
    val port: Int = 8085,
    val rateEngineUrl: String = "http://localhost:8081",
    val tariffMatcherUrl: String = "http://localhost:8082",
    val fxAuditUrl: String = "http://localhost:8083",
    val freightQuotesUrl: String = "http://localhost:8084",
    val upstreamTimeout: Duration = Duration.ofMillis(4000),
    val allowedOrigins: List<String> = listOf("*"),
    val version: String = "dev",
    val importComplianceUrl: String? = "http://localhost:8086",
    val savedQuotesUrl: String? = "http://localhost:8087",
) {
    companion object {
        fun fromEnv(env: Map<String, String> = System.getenv()): Config {
            fun url(name: String, fallback: String) = (env[name]?.trim()?.takeIf { it.isNotEmpty() } ?: fallback).trimEnd('/')
            val port = env["PORT"]?.trim()?.takeIf { it.isNotEmpty() }?.let {
                it.toIntOrNull()?.takeIf { p -> p in 1..65535 }
                    ?: throw IllegalArgumentException("PORT must be a port number between 1 and 65535")
            } ?: 8085
            val timeoutMs = env["UPSTREAM_TIMEOUT_MS"]?.trim()?.takeIf { it.isNotEmpty() }?.let {
                it.toLongOrNull()?.takeIf { t -> t in 100..60_000 }
                    ?: throw IllegalArgumentException("UPSTREAM_TIMEOUT_MS must be between 100 and 60000")
            } ?: 4000
            val origins = (env["CORS_ALLOWED_ORIGINS"] ?: "*").split(',')
                .map { it.trim().trimEnd('/') }
                .filter { it.isNotEmpty() }
            return Config(
                savedQuotesUrl = if (env["SAVED_QUOTES_URL"]?.trim()?.equals("off", ignoreCase = true) == true) null
                    else url("SAVED_QUOTES_URL", "http://localhost:8087"),
                importComplianceUrl = if (env["IMPORT_COMPLIANCE_URL"]?.trim()?.equals("off", ignoreCase = true) == true) null
                    else url("IMPORT_COMPLIANCE_URL", "http://localhost:8086"),
                port = port,
                rateEngineUrl = url("RATE_ENGINE_URL", "http://localhost:8081"),
                tariffMatcherUrl = url("TARIFF_MATCHER_URL", "http://localhost:8082"),
                fxAuditUrl = url("FX_AUDIT_URL", "http://localhost:8083"),
                freightQuotesUrl = url("FREIGHT_QUOTES_URL", "http://localhost:8084"),
                upstreamTimeout = Duration.ofMillis(timeoutMs),
                allowedOrigins = origins.ifEmpty { listOf("*") },
                version = env["APP_VERSION"]?.takeIf { it.isNotBlank() } ?: "dev",
            )
        }
    }
}
