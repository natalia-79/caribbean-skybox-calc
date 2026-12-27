namespace FreightQuotes;

/// <summary>Unit conversions used across parcels and rate cards.</summary>
public static class Units
{
    public const decimal CmPerInch = 2.54m;
    public const decimal KgPerLb = 0.45359237m;

    /// <summary>Cubic centimetres in one cubic inch (2.54^3).</summary>
    public const decimal CubicCmPerCubicInch = 16.387064m;

    public static bool IsLengthUnit(string? unit) => unit is "cm" or "in";

    public static bool IsWeightUnit(string? unit) => unit is "kg" or "lb";

    public static decimal LengthTo(decimal value, string from, string to)
    {
        if (from == to) return value;
        return to == "cm" ? value * CmPerInch : value / CmPerInch;
    }

    public static decimal WeightTo(decimal value, string from, string to)
    {
        if (from == to) return value;
        return to == "kg" ? value * KgPerLb : value / KgPerLb;
    }

    /// <summary>Converts a volume expressed in cubic <paramref name="from"/> units to cubic <paramref name="to"/> units.</summary>
    public static decimal VolumeTo(decimal volume, string from, string to)
    {
        if (from == to) return volume;
        return to == "cm" ? volume * CubicCmPerCubicInch : volume / CubicCmPerCubicInch;
    }

    /// <summary>The length unit a volumetric divisor is expressed in ("cm" for cm3 per kg, "in" for in3 per lb).</summary>
    public static string LengthUnitForWeight(string weightUnit) => weightUnit == "kg" ? "cm" : "in";
}
