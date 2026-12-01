import { useState, type FormEvent } from "react";
import styles from "./CreateSessionForm.module.scss";

type Props = {
    onCreate: (privateSession: boolean) => void;
    onJoin: (sessionIdOrToken: string) => void;
};

export default function CreateSessionForm({ onCreate, onJoin }: Props) {
    const [sessionCode, setSessionCode] = useState("");

    function submit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        if (sessionCode.trim()) onJoin(sessionCode.trim());
    }

    return (
        <section className={styles.panel}>
            <h2>Create a lobby</h2>
            <p className={styles.description}>Create a new public or private session which other players can join.</p>
            <div className={styles.createButtons}>
                <button className={styles.publicButton} onClick={() => onCreate(false)}>Create public session</button>
                <button className={styles.privateButton} onClick={() => onCreate(true)}>Create private session</button>
            </div>
            <form className={styles.joinForm} onSubmit={submit}>
                <label htmlFor="session-code">Session ID or join token</label>
                <div>
                    <input
                        id="session-code"
                        value={sessionCode}
                        onChange={(event) => setSessionCode(event.target.value)}
                        placeholder="Paste an invite"
                    />
                    <button className={styles.joinButton} type="submit">Join</button>
                </div>
            </form>
        </section>
    );
}