using System.Globalization;
using System.Net;
using System.Text;
using System.Text.Json;

namespace FreightQuotes;

/// <summary>Command-line mode: quote, forwarders and a container health check.</summary>
public static class Cli
{

    public static bool IsCliInvocation(string[] args) =>
        args.Length > 0 && (args[0] is "quote" or "forwarders" || args[0] is "--healthcheck" or "--help" or "-h" or "help");

    public static async Task<int> RunAsync(string[] args)
    {
        var command = args[0];
        var rest = args.Skip(1).ToArray();
        try
        {
            switch (command)
            {
                case "serve":
                    return 0; // handled by the web host
                case "--healthcheck":
                    return await HealthCheckAsync();
                case "forwarders":
                    return Forwarders(rest);
                case "quote":
                    return Quote(rest);
                default:
                    PrintUsage(Console.Out);
                    return 0;
            }
        }
        catch (ValidationException ex)
        {
            Console.Error.WriteLine("invalid request:");
            foreach (var e in ex.Errors) Console.Error.WriteLine("  - " + e);
            return 2;
        }
        catch (Exception ex) when (ex is IOException or JsonException or InvalidDataException or UnauthorizedAccessException)
        {
            Console.Error.WriteLine("error: " + ex.Message);
            return 2;
        }
    }

    private static void PrintUsage(TextWriter w)
    {
        w.WriteLine("Freight forwarder quote and volumetric weight comparator");
        w.WriteLine();
        w.WriteLine("Usage:");
        w.WriteLine("  freight-quotes serve                         HTTP API (PORT, default 8084)");
        w.WriteLine("  freight-quotes quote [request.json|-] [--format table|json]");
        w.WriteLine("  freight-quotes forwarders [--format table|json]");
        w.WriteLine("  freight-quotes --healthcheck                 exit 0 when /healthz answers");
        w.WriteLine();
        w.WriteLine("Environment:");
        w.WriteLine("  PORT                   listen port (default 8084)");
        w.WriteLine("  FREIGHT_QUOTES_CONFIG  path to the forwarder rate card JSON");
        w.WriteLine("  CORS_ALLOWED_ORIGINS   comma-separated origins (default *)");
    }

    private static string Format(string[] args)
    {
        for (var i = 0; i < args.Length - 1; i++)
        {
            if (args[i] == "--format") return args[i + 1].ToLowerInvariant();
        }
        var inline = args.FirstOrDefault(a => a.StartsWith("--format=", StringComparison.Ordinal));
        return inline is null ? "table" : inline["--format=".Length..].ToLowerInvariant();
    }

    private static int Forwarders(string[] args)
    {
        var catalog = RateCatalog.Load(RateCatalog.DefaultPath());
        if (Format(args) == "json")
        {
            Console.WriteLine(JsonSerializer.Serialize(catalog, new JsonSerializerOptions(RateCatalog.JsonOptions) { WriteIndented = true }));
            return 0;
        }
        Console.WriteLine(catalog.Disclaimer);
        Console.WriteLine();
        Console.WriteLine(string.Format(CultureInfo.InvariantCulture, "{0,-22} {1,-5} {2,-4} {3,8} {4,8} {5,7} {6,9}  origins",
            "forwarder", "mode", "unit", "divisor", "min US$", "fuel %", "handling"));
        foreach (var f in catalog.Forwarders)
        {
            foreach (var c in f.RateCards)
            {
                Console.WriteLine(string.Format(CultureInfo.InvariantCulture,
                    "{0,-22} {1,-5} {2,-4} {3,8:0.##} {4,8:0.00} {5,7:0.##} {6,9:0.00}  {7}",
                    f.Id, c.Mode, c.BillingUnit, c.DimDivisor, c.MinimumCharge, c.FuelSurchargePct, c.HandlingFee, string.Join(", ", f.Origins)));
            }
        }
        return 0;
    }

    private static int Quote(string[] args)
    {
        var positional = new List<string>();
        for (var i = 0; i < args.Length; i++)
        {
            if (args[i] == "--format") { i++; continue; }
            if (args[i].StartsWith("--format=", StringComparison.Ordinal)) continue;
            positional.Add(args[i]);
        }
        var source = positional.Count > 0 ? positional[0] : "-";
        var json = source == "-" ? Console.In.ReadToEnd() : File.ReadAllText(source);

        QuoteRequest? request;
        try
        {
            request = JsonSerializer.Deserialize<QuoteRequest>(json, ApiJson.RequestOptions);
        }
        catch (JsonException ex)
        {
            throw new ValidationException("invalid JSON: " + ex.Message);
        }
        if (request is null) throw new ValidationException("request body is required");

        var engine = new QuoteEngine(RateCatalog.Load(RateCatalog.DefaultPath()));
        var response = engine.Quote(request);

        if (Format(args) == "json")
        {
            Console.WriteLine(JsonSerializer.Serialize(response, new JsonSerializerOptions(ApiJson.ResponseOptions) { WriteIndented = true }));
        }
        else
        {
            Console.Write(RenderTable(response));
        }
        return response.Quotes.Count > 0 ? 0 : 1;
    }

    public static string RenderTable(QuoteResponse r)
    {
        var sb = new StringBuilder();
        var ci = CultureInfo.InvariantCulture;
        sb.AppendLine(string.Format(ci, "Origin: {0}  Destination: {1}  Mode: {2}  FX USD/TTD: {3}  Insured: {4}",
            r.Origin, r.Destination, r.Mode, r.FxRate, r.Insured ? "yes" : "no"));
        sb.AppendLine(string.Format(ci, "Parcels: {0}  Declared value: US${1:0.00}", r.Parcels.Count, r.TotalDeclaredValueUsd));
        foreach (var p in r.Parcels)
        {
            var dims = p.DimensionsSupplied
                ? string.Format(ci, "{0:0.##} x {1:0.##} x {2:0.##} cm", p.LengthCm, p.WidthCm, p.HeightCm)
                : "no dimensions";
            sb.AppendLine(string.Format(ci, "  {0}: {1}, {2:0.###} kg / {3:0.###} lb, US${4:0.00}",
                p.Ref, dims, p.ActualWeightKg, p.ActualWeightLb, p.DeclaredValueUsd));
        }
        sb.AppendLine();
        sb.AppendLine(string.Format(ci, "{0,2} {1,-22} {2,-4} {3,-4} {4,8} {5,10} {6,10} {7,9} {8,11}",
            "#", "forwarder", "mode", "unit", "billed", "separate", "consolid.", "saving", "TTD"));
        foreach (var q in r.Quotes)
        {
            sb.AppendLine(string.Format(ci, "{0,2} {1,-22} {2,-4} {3,-4} {4,8:0.##} {5,10:0.00} {6,10:0.00} {7,9:0.00} {8,11:0.00}",
                q.Rank, q.ForwarderId, q.Mode, q.BillingUnit, q.Consolidated.BilledWeight,
                q.Consolidation.SeparateTotalUsd, q.Consolidation.ConsolidatedTotalUsd, q.Consolidation.SavingsUsd, q.ComparisonTotalTtd));
            var h = q.LandedCostHandoff;
            var customs = h.Customs is null ? "" : string.Format(ci, "  taxes TT${0:0.00}", h.Customs.TotalTaxesTtd);
            sb.AppendLine(string.Format(ci, "   CIF handoff ({0}): freight US${1:0.00} / TT${2:0.00}, CIF US${3:0.00} / TT${4:0.00}{5}",
                h.ShipmentOption, h.FreightUsd, h.FreightTtd, h.CifUsd, h.CifTtd, customs));
        }
        foreach (var s in r.Skipped)
        {
            sb.AppendLine(string.Format(ci, "   skipped {0}{1}: {2}", s.ForwarderId, s.Mode == "" ? "" : " " + s.Mode, s.Reason));
        }
        sb.AppendLine();
        sb.AppendLine("Totals in US$ unless marked TTD. Ranked by the consolidated total when several parcels are quoted.");
        sb.AppendLine(r.Disclaimer);
        return sb.ToString();
    }

    private static async Task<int> HealthCheckAsync()
    {
        var port = Environment.GetEnvironmentVariable("PORT");
        if (string.IsNullOrWhiteSpace(port)) port = "8084";
        try
        {
            using var client = new HttpClient { Timeout = TimeSpan.FromSeconds(3) };
            using var response = await client.GetAsync("http://127.0.0.1:" + port + "/healthz");
            return response.StatusCode == HttpStatusCode.OK ? 0 : 1;
        }
        catch (Exception ex) when (ex is HttpRequestException or TaskCanceledException)
        {
            return 1;
        }
    }
}
