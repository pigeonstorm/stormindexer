#!/usr/bin/env swift

import Foundation
import UserNotifications

// Get command line arguments
let args = CommandLine.arguments
guard args.count >= 4 else {
    print("Usage: notify.swift <title> <message> <subtitle> [imagePath]")
    exit(1)
}

let title = args[1]
let message = args[2]
let subtitle = args[3]
let imagePath = args.count > 4 ? args[4] : nil

// Request notification authorization
let center = UNUserNotificationCenter.current()
center.requestAuthorization(options: [.alert, .sound]) { granted, error in
    if !granted {
        print("Notification permission denied")
        exit(1)
    }
}

// Create notification content
let content = UNMutableNotificationContent()
content.title = title
content.body = message
content.subtitle = subtitle
content.sound = .default

// Add image attachment if provided
if let imagePath = imagePath, FileManager.default.fileExists(atPath: imagePath) {
    let imageURL = URL(fileURLWithPath: imagePath)
    do {
        let attachment = try UNNotificationAttachment(identifier: "logo", url: imageURL, options: nil)
        content.attachments = [attachment]
    } catch {
        // If attachment fails, continue without image
    }
}

// Create notification request
let request = UNNotificationRequest(identifier: UUID().uuidString, content: content, trigger: nil)

// Schedule notification
center.add(request) { error in
    if let error = error {
        print("Error sending notification: \(error)")
        exit(1)
    }
    exit(0)
}

// Run the run loop briefly to allow async operations
RunLoop.current.run(until: Date(timeIntervalSinceNow: 0.1))


