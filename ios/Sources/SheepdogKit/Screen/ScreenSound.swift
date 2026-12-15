/// Mac sound plays only when on, with a sound stream, in the foreground and with no voice: the voice always wins.
public enum ScreenSoundRule {
    public enum State: String, Sendable { case on, off, unavailable, heldVoice = "held-voice", heldBackground = "held-background" }
    public static func state(on: Bool, available: Bool, suspended: Bool, voiceHeld: Bool) -> State {
        !on ? .off : !available ? .unavailable : voiceHeld ? .heldVoice : suspended ? .heldBackground : .on
    }
}
