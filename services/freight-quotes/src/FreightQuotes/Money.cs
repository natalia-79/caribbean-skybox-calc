namespace FreightQuotes;

/// <summary>Decimal money helpers. Amounts are rounded half away from zero, matching the calculator.</summary>
public static class Money
{
    public static decimal Round2(decimal value) => Math.Round(value, 2, MidpointRounding.AwayFromZero);

    public static decimal Round3(decimal value) => Math.Round(value, 3, MidpointRounding.AwayFromZero);

    public static decimal UsdToTtd(decimal usd, decimal fxRate) => Round2(usd * fxRate);

    /// <summary>Rounds a weight up to the next multiple of <paramref name="step"/>.</summary>
    public static decimal CeilToStep(decimal value, decimal step)
    {
        if (step <= 0) return value;
        var units = value / step;
        var whole = decimal.Truncate(units);
        // Guard against binary-free decimal noise such as 3.0000000001 steps.
        if (units - whole > 0.0000001m) whole += 1;
        return whole * step;
    }
}
