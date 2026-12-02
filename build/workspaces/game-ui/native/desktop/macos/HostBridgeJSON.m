#import "HostBridgeJSON.h"
#import <math.h>

typedef struct {
    const unsigned char *p, *end;
} VRCursor;
static void space(VRCursor *c) {
    while (c->p < c->end && (*c->p == ' ' || *c->p == '\n' || *c->p == '\r' || *c->p == '\t'))
        c->p++;
}
static BOOL string(VRCursor *c, NSString **key) {
    if (c->p == c->end || *c->p++ != '"')
        return NO;
    const unsigned char *start = c->p - 1;
    BOOL escaped = NO;
    while (c->p < c->end) {
        unsigned char ch = *c->p++;
        if (ch == '"') {
            if (key) {
                NSData *raw = [NSData dataWithBytes:start length:c->p - start];
                *key = escaped ? [NSJSONSerialization JSONObjectWithData:raw
                                                                 options:NSJSONReadingFragmentsAllowed
                                                                   error:nil]
                               : [[NSString alloc] initWithBytes:start + 1
                                                          length:c->p - start - 2
                                                        encoding:NSUTF8StringEncoding];
                if (![*key isKindOfClass:NSString.class])
                    return NO;
            }
            return YES;
        }
        if (ch < 32)
            return NO;
        if (ch == '\\') {
            escaped = YES;
            if (c->p == c->end)
                return NO;
            c->p++;
        }
    }
    return NO;
}
static BOOL value(VRCursor *c, NSUInteger depth) {
    space(c);
    if (c->p == c->end || depth > 128)
        return NO;
    if (*c->p == '"')
        return string(c, NULL);
    if (*c->p == '{' || *c->p == '[') {
        BOOL object = *c->p++ == '{';
        unsigned char close = object ? '}' : ']';
        NSMutableSet *keys = object ? [NSMutableSet set] : nil;
        space(c);
        if (c->p < c->end && *c->p == close) {
            c->p++;
            return YES;
        }
        for (;;) {
            if (object) {
                NSString *key;
                if (!string(c, &key) || [keys containsObject:key])
                    return NO;
                [keys addObject:key];
                space(c);
                if (c->p == c->end || *c->p++ != ':')
                    return NO;
            }
            if (!value(c, depth + 1))
                return NO;
            space(c);
            if (c->p == c->end)
                return NO;
            unsigned char next = *c->p++;
            if (next == close)
                return YES;
            if (next != ',')
                return NO;
            space(c);
        }
    }
    const unsigned char *start = c->p;
    while (c->p < c->end && *c->p != ',' && *c->p != ']' && *c->p != '}' && *c->p != ' ' && *c->p != '\r' &&
           *c->p != '\n' && *c->p != '\t')
        c->p++;
    return c->p > start; // Foundation validates scalar syntax.
}
BOOL VRUniqueJSONKeys(NSData *data) {
    VRCursor c = {data.bytes, (const unsigned char *)data.bytes + data.length};
    if (!value(&c, 0))
        return NO;
    space(&c);
    return c.p == c.end;
}
static BOOL charge(NSUInteger *cost, NSUInteger n, NSUInteger limit) {
    if (n > limit || *cost > limit - n)
        return NO;
    *cost += n;
    return YES;
}
static id snapshot(id v, NSUInteger *cost, NSUInteger limit, NSUInteger depth) {
    if (depth > 128)
        return nil;
    if ([v isKindOfClass:NSString.class]) {
        if ([v length] > limit || !charge(cost, 2, limit))
            return nil;
        for (NSUInteger i = 0; i < [v length]; i++) {
            unichar ch = [v characterAtIndex:i];
            NSUInteger n;
            if (ch == '"' || ch == '\\' || ch == '\b' || ch == '\f' || ch == '\n' || ch == '\r' || ch == '\t')
                n = 2;
            else if (ch < 32)
                n = 6;
            else if (ch < 128)
                n = 1;
            else if (ch < 2048)
                n = 2;
            else if (ch >= 0xd800 && ch <= 0xdbff && i + 1 < [v length] &&
                     [v characterAtIndex:i + 1] >= 0xdc00 && [v characterAtIndex:i + 1] <= 0xdfff) {
                n = 4;
                i++;
            } else if (ch >= 0xd800 && ch <= 0xdfff)
                return nil;
            else
                n = 3;
            if (!charge(cost, n, limit))
                return nil;
        }
        return [v copy];
    }
    if ([v isKindOfClass:NSNumber.class]) {
        if (!isfinite([v doubleValue]) || !charge(cost, 32, limit))
            return nil;
        return v;
    }
    if (v == NSNull.null)
        return charge(cost, 4, limit) ? v : nil;
    if ([v isKindOfClass:NSArray.class]) {
        if (!charge(cost, 2, limit))
            return nil;
        NSMutableArray *out = [NSMutableArray array];
        for (id item in v) {
            id copy = snapshot(item, cost, limit, depth + 1);
            if (!copy || !charge(cost, 1, limit))
                return nil;
            [out addObject:copy];
        }
        return [out copy];
    }
    if ([v isKindOfClass:NSDictionary.class]) {
        if (!charge(cost, 2, limit))
            return nil;
        NSMutableDictionary *out = [NSMutableDictionary dictionary];
        for (id key in v) {
            if (![key isKindOfClass:NSString.class])
                return nil;
            id k = snapshot(key, cost, limit, depth + 1), copy = snapshot(v[key], cost, limit, depth + 1);
            if (!k || !copy || !charge(cost, 2, limit))
                return nil;
            out[k] = copy;
        }
        return [out copy];
    }
    return nil;
}
id VRJSONSnapshot(id v, NSUInteger *cost, NSUInteger limit) { return snapshot(v, cost, limit, 0); }
