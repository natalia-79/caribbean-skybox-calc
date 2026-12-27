using System.Text.Json;
using FreightQuotes;

if (Cli.IsCliInvocation(args))
{
    return await Cli.RunAsync(args);
}

var builder = WebApplication.CreateBuilder(args);

var port = Environment.GetEnvironmentVariable("PORT");
if (string.IsNullOrWhiteSpace(Environment.GetEnvironmentVariable("ASPNETCORE_URLS")))
{
    builder.WebHost.UseUrls($"http://0.0.0.0:{(string.IsNullOrWhiteSpace(port) ? "8084" : port)}");
}

builder.Logging.AddSimpleConsole(o => o.SingleLine = true);

var catalog = RateCatalog.Load(RateCatalog.DefaultPath());
builder.Services.AddSingleton(catalog);
builder.Services.AddSingleton<QuoteEngine>();
builder.Services.ConfigureHttpJsonOptions(o =>
{
    o.SerializerOptions.PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower;
    o.SerializerOptions.PropertyNameCaseInsensitive = true;
});

var app = builder.Build();

var allowedOrigins = (Environment.GetEnvironmentVariable("CORS_ALLOWED_ORIGINS") ?? "*")
    .Split(',', StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries);

app.Use(async (context, next) =>
{
    var origin = context.Request.Headers.Origin.ToString();
    if (allowedOrigins.Contains("*"))
    {
        context.Response.Headers.AccessControlAllowOrigin = "*";
    }
    else if (!string.IsNullOrEmpty(origin) && allowedOrigins.Contains(origin))
    {
        context.Response.Headers.AccessControlAllowOrigin = origin;
        context.Response.Headers.Vary = "Origin";
    }
    context.Response.Headers.AccessControlAllowMethods = "GET, POST, OPTIONS";
    context.Response.Headers.AccessControlAllowHeaders = "Content-Type";
    if (HttpMethods.IsOptions(context.Request.Method))
    {
        context.Response.StatusCode = StatusCodes.Status204NoContent;
        return;
    }
    await next();
});

app.MapGet("/healthz", () => Results.Json(new { status = "ok", service = "freight-quotes" }));

app.MapGet("/readyz", (RateCatalog c) =>
    Results.Json(new { status = "ok", service = "freight-quotes", forwarders = c.Forwarders.Count }));

app.MapGet("/api/v1/freight/forwarders", (RateCatalog c) => Results.Json(new
{
    rates_label = c.RatesLabel,
    disclaimer = c.Disclaimer,
    default_fx_usd_ttd = c.DefaultFxUsdTtd,
    origins = c.KnownOrigins(),
    forwarders = c.Forwarders,
}, RateCatalog.JsonOptions));

app.MapPost("/api/v1/freight/quotes", async (HttpRequest http, QuoteEngine engine) =>
{
    QuoteRequest? request;
    try
    {
        request = await JsonSerializer.DeserializeAsync<QuoteRequest>(http.Body, ApiJson.RequestOptions);
    }
    catch (JsonException ex)
    {
        return Results.Json(new { error = "invalid JSON body", details = new[] { ex.Message } }, statusCode: StatusCodes.Status400BadRequest);
    }
    catch (BadHttpRequestException ex)
    {
        return Results.Json(new { error = "could not read request body", details = new[] { ex.Message } }, statusCode: StatusCodes.Status400BadRequest);
    }

    if (request is null)
    {
        return Results.Json(new { error = "validation failed", details = new[] { "request body is required" } }, statusCode: StatusCodes.Status400BadRequest);
    }

    try
    {
        return Results.Json(engine.Quote(request), ApiJson.ResponseOptions);
    }
    catch (ValidationException ex)
    {
        return Results.Json(new { error = "validation failed", details = ex.Errors }, statusCode: StatusCodes.Status400BadRequest);
    }
});

app.MapFallback(() => Results.Json(new { error = "not found" }, statusCode: StatusCodes.Status404NotFound));

app.Run();
return 0;

/// <summary>Serializer options for API requests and responses.</summary>
public static class ApiJson
{
    public static readonly JsonSerializerOptions RequestOptions = new()
    {
        PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower,
        PropertyNameCaseInsensitive = true,
        AllowTrailingCommas = true,
    };

    public static readonly JsonSerializerOptions ResponseOptions = new()
    {
        PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower,
    };
}

/// <summary>Exposes the entry point to the integration tests.</summary>
public partial class Program
{
}
