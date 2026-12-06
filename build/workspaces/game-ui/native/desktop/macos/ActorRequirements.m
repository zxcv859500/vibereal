#import "ActorRequirements.h"
#import "ExpressionEditor.h"

NSArray<NSString *> *VRActorRequirementIDs(void) {
    return @[@"body", @"render", @"collider", @"trigger", @"controller", @"tween"];
}
NSString *VRActorRequirementsError(id requirements) {
    if (!requirements) return nil;
    if (![requirements isKindOfClass:NSArray.class] || [requirements count] < 1 || [requirements count] > 6)
        return @"필요한 기능은 중복 없이 1~6개를 선택하세요. 요구가 없으면 항목을 명시적으로 해제하세요.";
    NSMutableSet *seen = [NSMutableSet set];
    for (id item in requirements) {
        if (![item isKindOfClass:NSString.class] || ![VRActorRequirementIDs() containsObject:item] || [seen containsObject:item])
            return @"필요한 기능에 없거나 중복된 항목이 있습니다.";
        [seen addObject:item];
    }
    return nil;
}
NSString *VRActorRequirementError(id target, NSDictionary *context, NSString *requirement, BOOL legacyCollision) {
    NSString *identifier; NSDictionary *parameter;
    if ([target isKindOfClass:NSString.class]) identifier = target;
    else if ([target isKindOfClass:NSDictionary.class]) {
        NSString *kind = target[@"kind"];
        if ([kind isEqual:@"actor"]) identifier = target[@"actor"];
        else if ([kind isEqual:@"event"] && [target[@"field"] isEqual:@"actor"]) identifier = context[@"event"][@"source"];
        else if ([kind isEqual:@"parameter"]) parameter = VRBehaviorDescriptor(context[@"function"][@"parameters"], target[@"parameter"]);
        // These values have no static identity. The public expression validator
        // checks their actor type; the runtime checks liveness and capabilities.
        else if ([kind isEqual:@"variable"] || ([kind isEqual:@"event"] && ![target[@"field"] isEqual:@"actor"])) {
            NSString *type=VRExpressionType(target,context,nil);
            if([type isEqual:@"actor"])return nil;
        }
    }
    NSMutableSet *available = [NSMutableSet set]; BOOL collision = NO;
    if (parameter) {
        if (![parameter[@"type"] isEqual:@"actor"]) return @"대상은 액터 자료형이어야 합니다.";
        NSString *error = VRActorRequirementsError(parameter[@"requires"]); if (error) return error;
        [available addObjectsFromArray:parameter[@"requires"] ?: @[]];
        id requiredCollision=parameter[@"requiresCollision"];
        if(requiredCollision && CFGetTypeID((__bridge CFTypeRef)requiredCollision)!=CFBooleanGetTypeID())return @"충돌체 필요는 참/거짓이어야 합니다.";
        collision = [requiredCollision boolValue] || [available containsObject:@"collider"] || [available containsObject:@"controller"];
        if (collision) [available addObject:@"body"];
    } else if(context[@"scene"][@"prefabActorRequirements"][identifier ?: @""]) {
        [available addObjectsFromArray:context[@"scene"][@"prefabActorRequirements"][identifier]];
        collision=[available containsObject:@"collider"] || [available containsObject:@"controller"];
        if(collision)[available addObject:@"body"];
    } else {
        NSDictionary *object = VRBehaviorDescriptor(context[@"scene"][@"objects"], identifier);
        if (!object) return @"현재 레벨에 대상 액터가 없습니다.";
        NSDictionary *components = object[@"components"];
        for (NSString *key in @[@"render", @"collider", @"trigger", @"controller"])
            if (components[key]) [available addObject:key];
        if ([@[@"player", @"tree", @"rock", @"lamp", @"platform"] containsObject:object[@"type"]] || components[@"collider"] || components[@"controller"])
            [available addObject:@"body"];
        // The legacy collision action is intentionally narrower than body existence.
        collision = [object[@"type"] isEqual:@"player"] || object[@"body"] || components[@"collider"] || components[@"controller"];
        BOOL allowedKind=[@[@"tree",@"rock",@"lamp",@"platform",@"gate",@"entity"] containsObject:object[@"type"]];
        BOOL staticBody=!object[@"body"] || ([object[@"body"] isKindOfClass:NSDictionary.class] && [object[@"body"][@"kind"] isEqual:@"static"]);
        BOOL staticCollider=!components[@"collider"] || ([components[@"collider"] isKindOfClass:NSDictionary.class] && ([components[@"collider"][@"kind"] isEqual:@"static"]||[components[@"collider"][@"kind"] isEqual:@"kinematic"]));
        if(allowedKind && !components[@"controller"] && staticBody && staticCollider)[available addObject:@"tween"];
    }
    if (legacyCollision && !collision)
        return parameter ? @"이 액터 인자는 ‘충돌체 필요’ 또는 충돌체·플레이어 조작 기능을 요구해야 합니다." : @"대상 액터에 충돌 전환을 지원하는 충돌체가 필요합니다.";
    if (requirement.length && ![available containsObject:requirement]) {
        NSString *label = VRBehaviorDescriptor(context[@"catalog"][@"expressions"][@"actorRequirements"], requirement)[@"label"] ?: requirement;
        return [NSString stringWithFormat:parameter ? @"액터 인자에 ‘%@’ 기능을 요구해야 합니다." : @"대상 액터에 ‘%@’ 기능이 필요합니다.", label];
    }
    return nil;
}
