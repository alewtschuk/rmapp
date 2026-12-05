// Darwin.mm - Serves as a native objective C wrapper to access MacOS NSFileManager and other MacOS native APIs

#import <Foundation/Foundation.h>
#import <CoreServices/CoreServices.h>

// Moves the file at path to the Trash
//
// Returns a heap allocated copy of the path the item now has in the Trash,
// which the caller must free, or NULL if the item could not be trashed
char *TrashItem(const char *path) {
    @autoreleasepool {
        NSString *filePath = [NSString stringWithUTF8String:path];
        NSURL *fileURL = [NSURL fileURLWithPath:filePath];
        NSURL *resultURL = nil;
        NSError *error = nil;

        BOOL success = [[NSFileManager defaultManager]
                        trashItemAtURL:fileURL
                        resultingItemURL:&resultURL
                        error:&error];

        if (!success) {
            fprintf(stderr, "[rmapp] Failed to move %s to Trash\n", path);
            return NULL;
        }

        // Trashing succeeded but the destination is unknown
        if (resultURL == nil) {
            return strdup("");
        }

        return strdup([[resultURL path] UTF8String]);
    }
}

// Gets the value for key from the bundle's Info.plist
//
// Returns a heap allocated copy the caller must free, or NULL if not found
char *BundleInfoString(const char *path, const char *key) {
    @autoreleasepool {
        NSString *pathStr = [NSString stringWithUTF8String:path];
        NSBundle *bundle = [NSBundle bundleWithPath:pathStr];
        id value = [bundle objectForInfoDictionaryKey:[NSString stringWithUTF8String:key]];

        if (![value isKindOfClass:[NSString class]]) {
            return NULL;
        }

        return strdup([(NSString *)value UTF8String]);
    }
}

// Gets Spotlight's last used date of the item at path as seconds since the Unix epoch
//
// Returns false if Spotlight has no last used date for the item
bool LastUsedDate(const char *path, double *out) {
    @autoreleasepool {
        CFStringRef pathStr = CFStringCreateWithCString(NULL, path, kCFStringEncodingUTF8);
        if (pathStr == NULL) {
            return false;
        }

        MDItemRef item = MDItemCreate(NULL, pathStr);
        CFRelease(pathStr);
        if (item == NULL) {
            return false;
        }

        CFTypeRef value = MDItemCopyAttribute(item, kMDItemLastUsedDate);
        CFRelease(item);
        if (value == NULL) {
            return false;
        }

        bool ok = false;
        if (CFGetTypeID(value) == CFDateGetTypeID()) {
            *out = CFDateGetAbsoluteTime((CFDateRef)value) + kCFAbsoluteTimeIntervalSince1970;
            ok = true;
        }
        CFRelease(value);

        return ok;
    }
}

// Gets the bundle identifier from the bundle's Info.plist
//
// Returns a heap allocated copy the caller must free, or NULL if not found
char *BundleIdentifier(const char *path) {
    @autoreleasepool {
        NSString *pathStr = [NSString stringWithUTF8String:path];
        NSBundle *bundle = [NSBundle bundleWithPath:pathStr];
        NSString *bundleID = [bundle bundleIdentifier];

        if (bundleID == nil) {
            return NULL;
        }

        return strdup([bundleID UTF8String]);
    }
}

// Gets the actual disk usage size of a file
uint64_t GetDiskUsageAtPath(const char *path) {
    @autoreleasepool {
        NSString *pathStr = [NSString stringWithUTF8String:path];
        NSURL *url = [NSURL fileURLWithPath:pathStr];

        // Check if it's a file
        NSNumber *isDirectory = nil;
        NSError *checkError = nil;
        [url getResourceValue:&isDirectory forKey:NSURLIsDirectoryKey error:&checkError];

        if (checkError) {
            NSLog(@"[rmapp] Failed to check if directory: %@ - %@", pathStr, checkError.localizedDescription);
            return 0;
        }

        // If not a directory, just return the file size
        if (![isDirectory boolValue]) {
            NSNumber *fileSize = nil;
            NSError *sizeError = nil;
            [url getResourceValue:&fileSize forKey:NSURLTotalFileAllocatedSizeKey error:&sizeError];
            if (sizeError || fileSize == nil) {
                NSLog(@"[rmapp] Could not retrieve file size for %@: %@", pathStr, sizeError.localizedDescription);
                return 0;
            }
            return [fileSize unsignedLongLongValue];
        }

        // Else, directory: walk it recursively
        NSFileManager *fm = [NSFileManager defaultManager];
        NSDirectoryEnumerator *enumerator = [fm enumeratorAtURL:url
                                     includingPropertiesForKeys:@[NSURLTotalFileAllocatedSizeKey]
                                                        options:NSDirectoryEnumerationSkipsHiddenFiles
                                                   errorHandler:^BOOL(NSURL *url, NSError *error) {
            NSLog(@"[rmapp] Could not retrieve disk usage for %@: %@", url.path, error.localizedDescription);
            return YES;
        }];

        uint64_t totalSize = 0;
        for (NSURL *fileURL in enumerator) {
            NSNumber *fileSize = nil;
            NSError *error = nil;
            [fileURL getResourceValue:&fileSize forKey:NSURLTotalFileAllocatedSizeKey error:&error];
            if (fileSize != nil) {
                totalSize += [fileSize unsignedLongLongValue];
            }
        }

        return totalSize;
    }
}