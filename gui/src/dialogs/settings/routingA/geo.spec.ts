import { describe, expect, test } from "vitest";
import {
  appendArgument,
  appendArguments,
  geoExpression,
  selectionExpressions,
} from "./geo";

describe("geoExpression", () => {
  test("formats geosite categories with sorted lowercase attributes", () => {
    expect(geoExpression("geosite.dat", "site", "GEOLOCATION-!CN", [])).toBe(
      "geosite:geolocation-!cn",
    );
    expect(
      geoExpression("geosite.dat", "site", "APPLE", ["CN", "ads", "cn"]),
    ).toBe("geosite:apple@ads@cn");
    expect(geoExpression("geosite.dat", "site", "GOOGLE", ["!CN"])).toBe(
      "geosite:google@!cn",
    );
  });

  test("formats geoip categories without attributes", () => {
    expect(geoExpression("geoip.dat", "ip", "PRIVATE", [])).toBe(
      "geoip:private",
    );
    expect(geoExpression("geoip.dat", "ip", "!CN")).toBe("geoip:!cn");
  });

  test("quotes ext arguments and keeps attributes inside the quotes", () => {
    expect(geoExpression("LoyalsoldierSite.dat", "site", "GFW", [])).toBe(
      'ext:"LoyalsoldierSite.dat:gfw"',
    );
    expect(
      geoExpression("LoyalsoldierSite.dat", "site", "APPLE", ["CN", "Ads"]),
    ).toBe('ext:"LoyalsoldierSite.dat:apple@ads@cn"');
    expect(geoExpression("custom-ip.dat", "ip", "Private", ["ignored"])).toBe(
      'ext:"custom-ip.dat:private"',
    );
  });
});

describe("appendArgument", () => {
  test("fills an empty condition and trims the new argument", () => {
    expect(appendArgument("", "  full: example.com  ")).toBe(
      "full: example.com",
    );
    expect(appendArgument("   ", "geosite:apple@cn")).toBe("geosite:apple@cn");
  });

  test("appends after existing plain and quoted arguments", () => {
    expect(appendArgument("full: example.com", 'ext:"a.dat:tag"')).toBe(
      'full: example.com, ext:"a.dat:tag"',
    );
    expect(
      appendArgument(
        'ext:"site.dat:tag@cn,other", domain: example.org',
        "geosite:cn",
      ),
    ).toBe('ext:"site.dat:tag@cn,other", domain: example.org, geosite:cn');
    expect(appendArgument("regexp: 'a,b', full: x", "geosite:cn")).toBe(
      "regexp: 'a,b', full: x, geosite:cn",
    );
  });

  test("refuses malformed argument lists instead of rewriting them", () => {
    expect(appendArgument('domain: "unterminated', "geosite:cn")).toBeNull();
    expect(appendArgument("domain: (unclosed", "geosite:cn")).toBeNull();
    expect(appendArgument("domain: closed)", "geosite:cn")).toBeNull();
    expect(appendArgument("full: a,, domain: b", "geosite:cn")).toBeNull();
    expect(appendArgument("full: a", "  ")).toBeNull();
  });
});

describe("appendArguments", () => {
  test("appends every argument in order", () => {
    expect(
      appendArguments("full: example.com", [
        "geosite:apple@cn",
        "geosite:google",
      ]),
    ).toBe("full: example.com, geosite:apple@cn, geosite:google");
    expect(appendArguments("", ["geoip:cn", "geoip:private"])).toBe(
      "geoip:cn, geoip:private",
    );
  });

  test("refuses the list when the existing arguments are malformed", () => {
    expect(
      appendArguments("domain: (unclosed", ["geosite:apple", "geosite:google"]),
    ).toBeNull();
  });
});

describe("selectionExpressions", () => {
  test("returns the single expression for a single selection", () => {
    expect(
      selectionExpressions({
        kind: "site",
        file: "geosite.dat",
        tag: "GOOGLE",
        attrs: [],
        expression: "geosite:google",
      }),
    ).toEqual(["geosite:google"]);
  });

  test("returns every selection expression in insertion order", () => {
    const apple = {
      kind: "site" as const,
      file: "geosite.dat",
      tag: "APPLE",
      attrs: ["cn"],
      expression: "geosite:apple@cn",
    };
    const google = {
      kind: "site" as const,
      file: "geosite.dat",
      tag: "GOOGLE",
      attrs: [],
      expression: "geosite:google",
    };
    expect(
      selectionExpressions({ ...apple, selections: [apple, google] }),
    ).toEqual(["geosite:apple@cn", "geosite:google"]);
  });
});
