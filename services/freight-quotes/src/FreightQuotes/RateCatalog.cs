using System.Text.Json;
using System.Text.Json.Serialization;

namespace FreightQuotes;

/// <summary>A weight tier: the per-unit rate applies to the whole billed weight when it is at or below <see cref="UpTo"/>.</summary>
public sealed class RateTier
{
    /// <summary>Upper bound of the tier in the card's billing unit. Null means no upper bound.</summary>
    public decimal? UpTo { get; set; }

    public decimal RatePerUnit { get; set; }
}

/// <summary>One mode (air or sea) offered by a forwarder.</summary>
public sealed class RateCard
{
    public string Mode { get; set; } = "";

    /// <summary>"lb" or "kg": the unit the card bills and prices in.</summary>
    public string BillingUnit { get; set; } = "lb";

    /// <summary>Volumetric divisor: cubic inches per lb when billing in lb, cubic centimetres per kg when billing in kg.</summary>
    public decimal DimDivisor { get; set; }

    /// <summary>Billing increment the chargeable weight is rounded up to (for example 1 or 0.5). Zero means no rounding.</summary>
    public decimal RoundingIncrement { get; set; } = 1m;

    public decimal MinimumCharge { get; set; }

    public decimal FuelSurchargePct { get; set; }

    public decimal HandlingFee { get; set; }

    /// <summary>Fee charged once per consolidated shipment, on top of handling.</summary>
    public decimal ConsolidationFee { get; set; }

    public decimal InsurancePct { get; set; }

    public decimal InsuranceMinimum { get; set; }

    public int TransitDaysMin { get; set; }

    public int TransitDaysMax { get; set; }

    public List<RateTier> Tiers { get; set; } = new();

    /// <summary>Finds the tier for a billed weight.</summary>
    public RateTier TierFor(decimal billedWeight)
    {
        foreach (var tier in Tiers)
        {
            if (tier.UpTo is null || billedWeight <= tier.UpTo.Value) return tier;
        }
        return Tiers[^1];
    }
}

public sealed class Forwarder
{
    public string Id { get; set; } = "";

    public string Name { get; set; } = "";

    /// <summary>Origins the forwarder collects from, lower case.</summary>
    public List<string> Origins { get; set; } = new();

    public List<RateCard> RateCards { get; set; } = new();

    public RateCard? CardFor(string mode) =>
        RateCards.FirstOrDefault(c => string.Equals(c.Mode, mode, StringComparison.OrdinalIgnoreCase));
}

/// <summary>Forwarder rate cards loaded from JSON.</summary>
public sealed class RateCatalog
{
    public string Disclaimer { get; set; } = "";

    public string RatesLabel { get; set; } = "";

    public decimal DefaultFxUsdTtd { get; set; } = 6.7716m;

    public List<Forwarder> Forwarders { get; set; } = new();

    public static readonly JsonSerializerOptions JsonOptions = new()
    {
        PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower,
        PropertyNameCaseInsensitive = true,
        ReadCommentHandling = JsonCommentHandling.Skip,
        AllowTrailingCommas = true,
        NumberHandling = JsonNumberHandling.AllowReadingFromString,
    };

    public static string DefaultPath()
    {
        var configured = Environment.GetEnvironmentVariable("FREIGHT_QUOTES_CONFIG");
        if (!string.IsNullOrWhiteSpace(configured)) return configured;
        return Path.Combine(AppContext.BaseDirectory, "config", "forwarders.json");
    }

    public static RateCatalog Load(string path)
    {
        using var stream = File.OpenRead(path);
        var catalog = JsonSerializer.Deserialize<RateCatalog>(stream, JsonOptions)
            ?? throw new InvalidDataException($"rate card config {path} is empty");
        catalog.Validate(path);
        return catalog;
    }

    public IReadOnlyList<string> KnownOrigins() =>
        Forwarders.SelectMany(f => f.Origins).Select(o => o.ToLowerInvariant()).Distinct().OrderBy(o => o).ToList();

    private void Validate(string path)
    {
        if (Forwarders.Count == 0) throw new InvalidDataException($"{path}: no forwarders defined");
        if (DefaultFxUsdTtd <= 0) throw new InvalidDataException($"{path}: default_fx_usd_ttd must be positive");
        var ids = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        foreach (var f in Forwarders)
        {
            if (string.IsNullOrWhiteSpace(f.Id)) throw new InvalidDataException($"{path}: forwarder without id");
            if (!ids.Add(f.Id)) throw new InvalidDataException($"{path}: duplicate forwarder id {f.Id}");
            if (f.Origins.Count == 0) throw new InvalidDataException($"{path}: forwarder {f.Id} has no origins");
            if (f.RateCards.Count == 0) throw new InvalidDataException($"{path}: forwarder {f.Id} has no rate cards");
            foreach (var c in f.RateCards)
            {
                var where = $"{path}: {f.Id}/{c.Mode}";
                if (c.Mode is not ("air" or "sea")) throw new InvalidDataException($"{where}: mode must be air or sea");
                if (!Units.IsWeightUnit(c.BillingUnit)) throw new InvalidDataException($"{where}: billing_unit must be lb or kg");
                if (c.DimDivisor <= 0) throw new InvalidDataException($"{where}: dim_divisor must be positive");
                if (c.RoundingIncrement < 0) throw new InvalidDataException($"{where}: rounding_increment cannot be negative");
                if (c.MinimumCharge < 0 || c.HandlingFee < 0 || c.ConsolidationFee < 0 || c.InsuranceMinimum < 0)
                    throw new InvalidDataException($"{where}: fees cannot be negative");
                if (c.FuelSurchargePct < 0 || c.InsurancePct < 0)
                    throw new InvalidDataException($"{where}: percentages cannot be negative");
                if (c.Tiers.Count == 0) throw new InvalidDataException($"{where}: no tiers");
                decimal previous = 0;
                for (var i = 0; i < c.Tiers.Count; i++)
                {
                    var t = c.Tiers[i];
                    if (t.RatePerUnit < 0) throw new InvalidDataException($"{where}: tier rate cannot be negative");
                    if (t.UpTo is null)
                    {
                        if (i != c.Tiers.Count - 1) throw new InvalidDataException($"{where}: open-ended tier must be last");
                    }
                    else
                    {
                        if (t.UpTo.Value <= previous) throw new InvalidDataException($"{where}: tier bounds must increase");
                        previous = t.UpTo.Value;
                    }
                }
                if (c.Tiers[^1].UpTo is not null)
                    throw new InvalidDataException($"{where}: last tier must be open-ended (up_to null)");
            }
        }
    }
}
