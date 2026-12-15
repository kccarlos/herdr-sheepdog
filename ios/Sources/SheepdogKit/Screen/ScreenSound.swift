/// Mac sound plays only when turned on for the session, with a sound stream
/// (High Performance), not in the background, and with no voice holding the
/// audio session: the voice always wins.
public enum ScreenSoundRule {
    public enum State: String, Sendable { case on, off, unavailable, heldVoice = "held-voice", heldBackground = "held-background" }

    public static func state(on: Bool, available: Bool, suspended: Bool, voiceHeld: Bool) -> State {
        !on ? .off : !available ? .unavailable : voiceHeld ? .heldVoice : suspended ? .heldBackground : .on
    }
}
